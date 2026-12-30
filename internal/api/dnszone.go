// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/bunnyway/terraform-provider-bunnynet/internal/memorycache"
	"github.com/bunnyway/terraform-provider-bunnynet/internal/utils"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"io"
	"net/http"
)

// listPerPage is the largest page size the API allows for a list.
const listPerPage = 1000

type DnsZone struct {
	Id                            int64       `json:"Id,omitempty"`
	Domain                        string      `json:"Domain"`
	CustomNameserversEnabled      bool        `json:"CustomNameserversEnabled"`
	Nameserver1                   string      `json:"Nameserver1"`
	Nameserver2                   string      `json:"Nameserver2"`
	SoaEmail                      string      `json:"SoaEmail"`
	LoggingEnabled                bool        `json:"LoggingEnabled"`
	LoggingIPAnonymizationEnabled bool        `json:"LoggingIPAnonymizationEnabled"`
	LogAnonymizationType          uint8       `json:"LogAnonymizationType"`
	Records                       []DnsRecord `json:"Records"`
	DnssecEnabled                 bool        `json:"DnsSecEnabled"`
	DnssecDigest                  string      `json:"-"`
	DnssecDigestType              uint8       `json:"-"`
	DnssecAlgorithm               uint8       `json:"-"`
	DnssecPublicKey               string      `json:"-"`
	DnssecKeyTag                  uint16      `json:"-"`
	DnssecFlags                   uint16      `json:"-"`
}

type dnssecInfo struct {
	Enabled      bool   `json:"Enabled"`
	DsRecord     string `json:"DsRecord"`
	Digest       string `json:"Digest"`
	DigestType   string `json:"DigestType"`
	Algorithm    int    `json:"Algorithm"`
	PublicKey    string `json:"PublicKey"`
	KeyTag       int    `json:"KeyTag"`
	Flags        int    `json:"Flags"`
	DsConfigured bool   `json:"DsConfigured"`
}

var dnsCache = memorycache.New[int64, DnsZone]()

// GetDnsZoneFresh reads the zone from the API even when the cache holds it, and
// stores what it read.
func (c *Client) GetDnsZoneFresh(ctx context.Context, id int64) (DnsZone, error) {
	dnsCache.Delete(id)

	return c.GetDnsZone(ctx, id)
}

func (c *Client) GetDnsZone(ctx context.Context, id int64) (DnsZone, error) {
	v, keep, ok := dnsCache.Get(id)
	if ok {
		tflog.Debug(ctx, fmt.Sprintf("dnsCache.Get(%d)", id))
		return *v, nil
	}

	var data DnsZone

	resp, err := c.doRequest(ctx, http.MethodGet, fmt.Sprintf("/dnszone/%d", id), nil)
	if err != nil {
		return data, err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode == http.StatusNotFound {
		return data, ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		err := extractErrorMessage(resp)
		if err != nil {
			return data, err
		}

		return data, errors.New("get dnszone failed with " + resp.Status)
	}

	bodyResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return data, err
	}

	err = json.Unmarshal(bodyResp, &data)
	if err != nil {
		return data, err
	}

	utils.Drain(resp.Body) // force drain before the next request

	if data.DnssecEnabled {
		info, err := c.postDnssec(ctx, id)
		if err != nil {
			return data, err
		}

		hydrateDnsZoneWithDnssec(&data, &info)
	}

	keep(data)

	return data, nil
}

func (c *Client) GetDnsZoneByDomain(ctx context.Context, domain string) (DnsZone, error) {
	zones, err := c.ListDnsZones(ctx)
	if err != nil {
		return DnsZone{}, err
	}

	for _, record := range zones {
		if record.Domain == domain {
			if record.DnssecEnabled {
				info, err := c.postDnssec(ctx, record.Id)
				if err != nil {
					return DnsZone{}, err
				}

				hydrateDnsZoneWithDnssec(&record, &info)
			}

			return record, nil
		}
	}

	return DnsZone{}, fmt.Errorf("dnszone \"%s\" not found", domain)
}

// ListDnsZones returns every DNS zone of the account, reading the list page by page.
func (c *Client) ListDnsZones(ctx context.Context) ([]DnsZone, error) {
	var zones []DnsZone

	for page := 1; ; page++ {
		resp, err := c.doRequest(ctx, http.MethodGet, fmt.Sprintf("/dnszone?page=%d&perPage=%d", page, listPerPage), nil)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode != http.StatusOK {
			err := extractErrorMessage(resp)
			utils.Drain(resp.Body)
			if err != nil {
				return nil, err
			}

			return nil, errors.New("list dnszones failed with " + resp.Status)
		}

		bodyResp, err := io.ReadAll(resp.Body)
		utils.Drain(resp.Body) // force drain before the next request
		if err != nil {
			return nil, err
		}

		var result struct {
			Items        []DnsZone `json:"Items"`
			HasMoreItems bool      `json:"HasMoreItems"`
		}

		err = json.Unmarshal(bodyResp, &result)
		if err != nil {
			return nil, err
		}

		zones = append(zones, result.Items...)
		if !result.HasMoreItems || len(result.Items) == 0 {
			return zones, nil
		}
	}
}

func (c *Client) CreateDnsZone(ctx context.Context, data DnsZone) (DnsZone, error) {
	var dataApiResult DnsZone

	body, err := json.Marshal(map[string]string{
		"Domain": data.Domain,
	})

	if err != nil {
		return dataApiResult, err
	}

	resp, err := c.doRequest(ctx, http.MethodPost, "/dnszone", body)
	if err != nil {
		return dataApiResult, err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusCreated {
		err := extractErrorMessage(resp)
		if err != nil {
			return dataApiResult, err
		}

		return dataApiResult, errors.New("create dnszone failed with " + resp.Status)
	}

	bodyResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return dataApiResult, err
	}

	err = json.Unmarshal(bodyResp, &dataApiResult)
	if err != nil {
		return dataApiResult, err
	}

	utils.Drain(resp.Body) // force drain before the next request

	data.Id = dataApiResult.Id
	dataApiResult, err = c.UpdateDnsZone(ctx, data)
	if err != nil {
		_ = c.DeleteDnsZone(ctx, data.Id)
	}

	if dataApiResult.DnssecEnabled {
		info, err := c.postDnssec(ctx, dataApiResult.Id)
		if err != nil {
			return dataApiResult, err
		}

		hydrateDnsZoneWithDnssec(&dataApiResult, &info)
	}

	return dataApiResult, err
}

func (c *Client) UpdateDnsZone(ctx context.Context, dataApi DnsZone) (DnsZone, error) {
	id := dataApi.Id

	dnsCache.Delete(id)

	body, err := json.Marshal(dataApi)
	if err != nil {
		return DnsZone{}, err
	}

	resp, err := c.doRequest(ctx, http.MethodPost, fmt.Sprintf("/dnszone/%d", id), body)
	if err != nil {
		return DnsZone{}, err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusOK {
		err := extractErrorMessage(resp)
		if err != nil {
			return DnsZone{}, err
		}

		return DnsZone{}, errors.New("update dnszone failed with " + resp.Status)
	}

	utils.Drain(resp.Body) // force drain before the next request

	if dataApi.DnssecEnabled {
		_, err = c.postDnssec(ctx, dataApi.Id)
		if err != nil {
			return DnsZone{}, err
		}
	} else {
		err = c.deleteDnssec(ctx, dataApi.Id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return DnsZone{}, err
		}
	}

	// a read that ran beside the write may have kept the zone as it was before it
	dnsCache.Delete(id)

	dataApiResult, err := c.GetDnsZone(ctx, id)
	if err != nil {
		return dataApiResult, err
	}

	return dataApiResult, nil
}

func (c *Client) DeleteDnsZone(ctx context.Context, id int64) error {
	dnsCache.Delete(id)

	resp, err := c.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/dnszone/%d", id), nil)
	if err != nil {
		return err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}

	if resp.StatusCode != http.StatusNoContent {
		err := extractErrorMessage(resp)
		if err != nil {
			return err
		}

		return errors.New("delete dnszone failed with " + resp.Status)
	}

	return nil
}

func (c *Client) postDnssec(ctx context.Context, zoneId int64) (dnssecInfo, error) {
	var dataApiResult dnssecInfo

	resp, err := c.doRequest(ctx, http.MethodPost, fmt.Sprintf("/dnszone/%d/dnssec", zoneId), nil)
	if err != nil {
		return dataApiResult, err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusOK {
		err := extractErrorMessage(resp)
		if err != nil {
			return dataApiResult, err
		}

		return dataApiResult, errors.New("DNSSEC endpoint failed with " + resp.Status)
	}

	bodyResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return dataApiResult, err
	}

	err = json.Unmarshal(bodyResp, &dataApiResult)
	return dataApiResult, err
}

func (c *Client) deleteDnssec(ctx context.Context, zoneId int64) error {
	resp, err := c.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/dnszone/%d/dnssec", zoneId), nil)
	if err != nil {
		return err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		err := extractErrorMessage(resp)
		if err != nil {
			return err
		}

		return errors.New("DNSSEC endpoint failed with " + resp.Status)
	}

	return nil
}

func hydrateDnsZoneWithDnssec(data *DnsZone, info *dnssecInfo) {
	data.DnssecEnabled = true
	data.DnssecDigest = info.Digest
	data.DnssecAlgorithm = uint8(info.Algorithm)
	data.DnssecPublicKey = info.PublicKey
	data.DnssecKeyTag = uint16(info.KeyTag)
	data.DnssecFlags = uint16(info.Flags)

	switch info.DigestType {
	case "SHA256 (2)":
		data.DnssecDigestType = 2
	default:
		panic("unsupported digest type")
	}
}
