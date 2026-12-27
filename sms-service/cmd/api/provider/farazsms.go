package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sms-service/cmd/api/utils"
	"sms-service/data"
	"strconv"
	"strings"
	"time"
)

const (
	farazSMSSimplePath  = "/ws/v1/sms/simple"
	farazSMSNumberFmt   = "english"
	farazSMSMaxResponse = 64 * 1024
	farazSMSUnconfirmed = "Faraz SMS send outcome could not be confirmed"
)

type FarazSMSSimpleRequest struct {
	Text         string   `json:"text"`
	Recipients   []string `json:"recipients"`
	LineNumber   string   `json:"line_number"`
	NumberFormat string   `json:"number_format"`
}

type FarazSMSResponsePayload struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    *struct {
		ID     int64  `json:"id"`
		Type   string `json:"type"`
		Status string `json:"status"`
	} `json:"data"`
}

var farazHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
	// Never forward the API key or replay a send on redirect.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var farazUpdateSMS = func(sms data.SendSMS) {
	sms.Update(sms.ID, sms)
}

func FarazSMSSendSms(messages []data.SendSMS) {
	if len(messages) == 0 {
		return
	}

	recipients := make([]string, len(messages))
	for i, sms := range messages {
		recipients[i] = farazNormalizeReceptor(sms.Receptor)
	}

	// A failed response does not prove that the provider did not accept the SMS.
	// Send once and record the outcome instead of retrying a chargeable request.
	identity, err := farazSMSPost(FarazSMSSimpleRequest{
		Text:         messages[0].Message,
		Recipients:   recipients,
		LineNumber:   messages[0].SenderNumber,
		NumberFormat: farazSMSNumberFmt,
	})

	status := 3
	errorMessage := ""
	if err != nil {
		status = 4
		errorMessage = err.Error()
	}
	statusText := utils.StatusText(int16(status))
	now := time.Now()
	for _, sms := range messages {
		sms.Identity = identity
		sms.Status = status
		sms.Error = errorMessage
		sms.StatusText = statusText
		sms.SendTime = now
		sms.UpdatedAt = now
		farazUpdateSMS(sms)
	}
}

func FarazSMSSendSMSArray(messages []data.SendSMS) {
	for i := range messages {
		FarazSMSSendSms(messages[i : i+1])
	}
}

func farazSMSPost(payload FarazSMSSimpleRequest) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", errors.New("could not encode Faraz SMS request")
	}

	baseURL := strings.TrimRight(ProviderConfig.Providers.FarazSMS.BaseUrl, "/")
	request, err := http.NewRequest(http.MethodPost, baseURL+farazSMSSimplePath, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("could not create Faraz SMS request")
	}
	request.Header.Set("Api-Key", ProviderConfig.Providers.FarazSMS.ApiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	resp, err := farazHTTPClient.Do(request)
	if err != nil {
		return "", errors.New(farazSMSUnconfirmed)
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, farazSMSMaxResponse+1))
	if err != nil || len(responseBody) > farazSMSMaxResponse {
		return "", errors.New(farazSMSUnconfirmed)
	}

	var result FarazSMSResponsePayload
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return "", errors.New(farazSMSUnconfirmed)
	}
	if resp.StatusCode == http.StatusOK && result.Status == "success" && result.Data != nil && result.Data.ID > 0 {
		return strconv.FormatInt(result.Data.ID, 10), nil
	}
	if resp.StatusCode >= 500 || result.Status == "" || result.Status == "success" {
		return "", errors.New(farazSMSUnconfirmed)
	}
	if result.Message != "" {
		return "", errors.New(result.Message)
	}
	return "", fmt.Errorf("Faraz SMS rejected the send (HTTP %d)", resp.StatusCode)
}

func farazNormalizeReceptor(receptor string) string {
	normalized := strings.TrimSpace(receptor)
	normalized = strings.TrimPrefix(normalized, "+")
	switch {
	case strings.HasPrefix(normalized, "0098") && len(normalized) == 14:
		return "0" + normalized[4:]
	case strings.HasPrefix(normalized, "98") && len(normalized) == 12:
		return "0" + normalized[2:]
	case strings.HasPrefix(normalized, "9") && len(normalized) == 10:
		return "0" + normalized
	default:
		return normalized
	}
}
