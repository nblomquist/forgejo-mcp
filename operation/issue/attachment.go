package issue

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"codeberg.org/goern/forgejo-mcp/v2/operation/params"
	"codeberg.org/goern/forgejo-mcp/v2/pkg/flag"
	"codeberg.org/goern/forgejo-mcp/v2/pkg/log"
	"codeberg.org/goern/forgejo-mcp/v2/pkg/to"

	"github.com/mark3labs/mcp-go/mcp"
)

const (
	ListIssueAttachmentsToolName = "list_issue_attachments"
	GetIssueAttachmentToolName   = "get_issue_attachment"
)

// IssueAttachment represents an attachment on an issue
type IssueAttachment struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Size          int64  `json:"size"`
	DownloadCount int64  `json:"download_count"`
	Created       string `json:"created_at"`
	UUID          string `json:"uuid"`
	DownloadURL   string `json:"browser_download_url"`
}

var (
	ListIssueAttachmentsTool = mcp.NewTool(
		ListIssueAttachmentsToolName,
		mcp.WithDescription("List attachments on an issue"),
		mcp.WithString("owner", mcp.Required(), mcp.Description(params.Owner)),
		mcp.WithString("repo", mcp.Required(), mcp.Description(params.Repo)),
		mcp.WithNumber("index", mcp.Required(), mcp.Description(params.IssueIndex)),
	)

	GetIssueAttachmentTool = mcp.NewTool(
		GetIssueAttachmentToolName,
		mcp.WithDescription("Download issue attachment content (returns base64-encoded bytes)"),
		mcp.WithString("owner", mcp.Required(), mcp.Description(params.Owner)),
		mcp.WithString("repo", mcp.Required(), mcp.Description(params.Repo)),
		mcp.WithNumber("index", mcp.Required(), mcp.Description(params.IssueIndex)),
		mcp.WithNumber("attachment_id", mcp.Required(), mcp.Description("Attachment ID")),
	)
)

// makeAPIRequest performs an authenticated request to the Forgejo API
func makeAPIRequest(method, path string) (*http.Response, error) {
	baseURL := strings.TrimSuffix(flag.URL, "/")
	url := fmt.Sprintf("%s/api/v1%s", baseURL, path)

	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", fmt.Sprintf("token %s", flag.Token))
	req.Header.Set("Accept", "application/json")

	client := &http.Client{}
	return client.Do(req)
}

func ListIssueAttachmentsFn(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	log.Debugf("Called ListIssueAttachmentsFn")
	owner, ok := req.Params.Arguments["owner"].(string)
	if !ok {
		return to.ErrorResult(fmt.Errorf("owner is required"))
	}
	repo, ok := req.Params.Arguments["repo"].(string)
	if !ok {
		return to.ErrorResult(fmt.Errorf("repo is required"))
	}
	index, ok := req.Params.Arguments["index"].(float64)
	if !ok {
		return to.ErrorResult(fmt.Errorf("index is required"))
	}

	path := fmt.Sprintf("/repos/%s/%s/issues/%d/assets", owner, repo, int64(index))
	resp, err := makeAPIRequest("GET", path)
	if err != nil {
		return to.ErrorResult(fmt.Errorf("list issue attachments err: %v", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return to.ErrorResult(fmt.Errorf("list issue attachments failed (status %d): %s", resp.StatusCode, string(body)))
	}

	var attachments []IssueAttachment
	if err := json.NewDecoder(resp.Body).Decode(&attachments); err != nil {
		return to.ErrorResult(fmt.Errorf("decode attachments err: %v", err))
	}

	return to.TextResult(attachments)
}

func GetIssueAttachmentFn(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	log.Debugf("Called GetIssueAttachmentFn")
	owner, ok := req.Params.Arguments["owner"].(string)
	if !ok {
		return to.ErrorResult(fmt.Errorf("owner is required"))
	}
	repo, ok := req.Params.Arguments["repo"].(string)
	if !ok {
		return to.ErrorResult(fmt.Errorf("repo is required"))
	}
	index, ok := req.Params.Arguments["index"].(float64)
	if !ok {
		return to.ErrorResult(fmt.Errorf("index is required"))
	}
	attachmentID, ok := req.Params.Arguments["attachment_id"].(float64)
	if !ok {
		return to.ErrorResult(fmt.Errorf("attachment_id is required"))
	}

	// First, get attachment metadata to find the download URL
	metaPath := fmt.Sprintf("/repos/%s/%s/issues/%d/assets/%d", owner, repo, int64(index), int64(attachmentID))
	metaResp, err := makeAPIRequest("GET", metaPath)
	if err != nil {
		return to.ErrorResult(fmt.Errorf("get attachment metadata err: %v", err))
	}
	defer metaResp.Body.Close()

	if metaResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(metaResp.Body)
		return to.ErrorResult(fmt.Errorf("get attachment metadata failed (status %d): %s", metaResp.StatusCode, string(body)))
	}

	var attachment IssueAttachment
	if err := json.NewDecoder(metaResp.Body).Decode(&attachment); err != nil {
		return to.ErrorResult(fmt.Errorf("decode attachment err: %v", err))
	}

	// Download the actual file content
	downloadReq, err := http.NewRequest("GET", attachment.DownloadURL, nil)
	if err != nil {
		return to.ErrorResult(fmt.Errorf("create download request err: %v", err))
	}
	downloadReq.Header.Set("Authorization", fmt.Sprintf("token %s", flag.Token))

	client := &http.Client{}
	downloadResp, err := client.Do(downloadReq)
	if err != nil {
		return to.ErrorResult(fmt.Errorf("download attachment err: %v", err))
	}
	defer downloadResp.Body.Close()

	if downloadResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(downloadResp.Body)
		return to.ErrorResult(fmt.Errorf("download attachment failed (status %d): %s", downloadResp.StatusCode, string(body)))
	}

	data, err := io.ReadAll(downloadResp.Body)
	if err != nil {
		return to.ErrorResult(fmt.Errorf("read attachment data err: %v", err))
	}

	// Return as base64 for binary safety
	encoded := base64.StdEncoding.EncodeToString(data)
	result := fmt.Sprintf("filename:%s\nbase64:%s", attachment.Name, encoded)
	return mcp.NewToolResultText(result), nil
}
