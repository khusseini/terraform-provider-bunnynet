// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/bunnyway/terraform-provider-bunnynet/internal/utils"
	"io"
	"net/http"
)

const ScriptTypeDns = 0
const ScriptTypeStandalone = 1
const ScriptTypeMiddleware = 2

type ComputeScript struct {
	Id               int64  `json:"Id,omitempty"`
	ScriptType       uint8  `json:"ScriptType"`
	Name             string `json:"Name"`
	Content          string `json:"Content"`
	DeploymentKey    string `json:"DeploymentKey,omitempty"`
	Release          string `json:"-"`
	CurrentReleaseId int64  `json:"CurrentReleaseId,omitempty"`
}

func (c *Client) GetComputeScript(ctx context.Context, id int64) (ComputeScript, error) {
	data, err := c.getComputeScriptInfo(ctx, id)
	if err != nil {
		return data, err
	}

	// A script serves its live release only, so that is its content: empty without one, so that the next apply
	// publishes a script whose publish failed or whose release is gone.
	release, err := c.GetComputeScriptActiveRelease(ctx, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return data, err
	}

	data.Content = release.Code
	data.Release = release.Uuid

	return data, nil
}

func (c *Client) getComputeScriptInfo(ctx context.Context, id int64) (ComputeScript, error) {
	var data ComputeScript

	resp, err := c.doRequest(ctx, http.MethodGet, fmt.Sprintf("/compute/script/%d", id), nil)
	if err != nil {
		return data, err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode == http.StatusNotFound {
		return data, ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		err = extractErrorMessage(resp)
		if err != nil {
			return data, err
		}
		return data, errors.New(resp.Status)
	}

	bodyResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return data, err
	}

	err = json.Unmarshal(bodyResp, &data)
	if err != nil {
		return data, err
	}

	return data, nil
}

func (c *Client) CreateComputeScript(ctx context.Context, dataApi ComputeScript) (ComputeScript, error) {
	dataApiResult, err := c.createComputeScript(ctx, dataApi)
	if err != nil {
		return dataApiResult, err
	}

	err = c.setComputeScriptCode(ctx, dataApiResult.Id, dataApi.Content)
	if err != nil {
		return dataApiResult, err
	}

	err = c.publishAndReadBack(ctx, dataApiResult.Id, dataApi.Content)
	if err != nil {
		return dataApiResult, err
	}

	return c.GetComputeScript(ctx, dataApiResult.Id)
}

func (c *Client) createComputeScript(ctx context.Context, data ComputeScript) (ComputeScript, error) {
	var dataApiResult ComputeScript

	body, err := json.Marshal(map[string]interface{}{
		"Name":                 data.Name,
		"ScriptType":           data.ScriptType,
		"CreateLinkedPullZone": false,
	})

	if err != nil {
		return dataApiResult, err
	}

	resp, err := c.doRequest(ctx, http.MethodPost, "/compute/script", body)
	if err != nil {
		return dataApiResult, err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusCreated {
		err = extractErrorMessage(resp)
		if err != nil {
			return dataApiResult, err
		}
		return dataApiResult, errors.New(resp.Status)
	}

	bodyResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return dataApiResult, err
	}

	err = json.Unmarshal(bodyResp, &dataApiResult)
	if err != nil {
		return dataApiResult, err
	}

	return dataApiResult, nil
}

func (c *Client) setComputeScriptCode(ctx context.Context, id int64, content string) error {
	body, err := json.Marshal(map[string]string{
		"Code": content,
	})

	if err != nil {
		return err
	}

	resp, err := c.doRequest(ctx, http.MethodPost, fmt.Sprintf("/compute/script/%d/code", id), body)
	if err != nil {
		return err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusNoContent {
		err = extractErrorMessage(resp)
		if err != nil {
			return err
		}
		return errors.New(resp.Status)
	}

	return nil
}

func (c *Client) UpdateComputeScript(ctx context.Context, data ComputeScript, previousData ComputeScript) (ComputeScript, error) {
	id := data.Id

	// update info
	if data.Name != previousData.Name {
		err := c.updateComputeScript(ctx, id, data)
		if err != nil {
			return data, err
		}
	}

	// update code
	if data.Content != previousData.Content {
		err := c.setComputeScriptCode(ctx, id, data.Content)
		if err != nil {
			return data, err
		}

		err = c.publishAndReadBack(ctx, id, data.Content)
		if err != nil {
			return data, err
		}
	}

	return c.GetComputeScript(ctx, id)
}

func (c *Client) updateComputeScript(ctx context.Context, id int64, data ComputeScript) error {
	body, err := json.Marshal(map[string]string{
		"Name": data.Name,
	})

	if err != nil {
		return err
	}

	resp, err := c.doRequest(ctx, http.MethodPost, fmt.Sprintf("/compute/script/%d", id), body)
	if err != nil {
		return err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusOK {
		err = extractErrorMessage(resp)
		if err != nil {
			return err
		}
		return errors.New(resp.Status)
	}

	return nil
}

func (c *Client) DeleteComputeScript(ctx context.Context, id int64) error {
	resp, err := c.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/compute/script/%d", id), nil)
	if err != nil {
		return err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}

	if resp.StatusCode != http.StatusNoContent {
		err = extractErrorMessage(resp)
		if err != nil {
			return err
		}
		return errors.New(resp.Status)
	}

	return nil
}

// publishAndReadBack publishes the draft and reads the live release: a publish can succeed and change nothing, and
// another run can write its draft in between.
func (c *Client) publishAndReadBack(ctx context.Context, id int64, content string) error {
	if err := c.publishComputeScript(ctx, ComputeScript{Id: id}); err != nil {
		return err
	}

	release, err := c.GetComputeScriptActiveRelease(ctx, id)
	if err != nil {
		return fmt.Errorf("read the published release of script %d: %w", id, err)
	}

	if release.Code != content {
		return fmt.Errorf("script %d was published, but its live release does not hold the configured content; apply again", id)
	}

	return nil
}

func (c *Client) publishComputeScript(ctx context.Context, data ComputeScript) error {
	body, err := json.Marshal(map[string]string{
		"Note": "",
	})

	if err != nil {
		return err
	}

	resp, err := c.doRequest(ctx, http.MethodPost, fmt.Sprintf("/compute/script/%d/publish", data.Id), body)
	if err != nil {
		return err
	}

	defer utils.Drain(resp.Body)

	if resp.StatusCode != http.StatusNoContent {
		err = extractErrorMessage(resp)
		if err != nil {
			return err
		}
		return errors.New(resp.Status)
	}

	return nil
}

// ListComputeScripts returns every compute script of the account that is no DNS script, reading the list page by
// page. The scripts hold no code; GetComputeScript reads it.
func (c *Client) ListComputeScripts(ctx context.Context) ([]ComputeScript, error) {
	var scripts []ComputeScript

	for page := 1; ; page++ {
		resp, err := c.doRequest(ctx, http.MethodGet, fmt.Sprintf("/compute/script?page=%d&perPage=%d", page, listPerPage), nil)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode != http.StatusOK {
			err := extractErrorMessage(resp)
			utils.Drain(resp.Body)
			if err != nil {
				return nil, err
			}

			return nil, errors.New("list compute scripts failed with " + resp.Status)
		}

		bodyResp, err := io.ReadAll(resp.Body)
		utils.Drain(resp.Body)
		if err != nil {
			return nil, err
		}

		var result struct {
			Items        []ComputeScript `json:"Items"`
			HasMoreItems bool            `json:"HasMoreItems"`
		}

		err = json.Unmarshal(bodyResp, &result)
		if err != nil {
			return nil, err
		}

		for _, script := range result.Items {
			if script.ScriptType != ScriptTypeDns {
				scripts = append(scripts, script)
			}
		}

		if !result.HasMoreItems || len(result.Items) == 0 {
			return scripts, nil
		}
	}
}
