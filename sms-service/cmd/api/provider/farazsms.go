package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"sms-service/cmd/api/utils"
	"sms-service/data"
	"strings"
	"time"
)

const (
	farazSMSSimplePath = "/ws/v1/sms/simple"
	farazSMSNumberFmt  = "english"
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

var farazHTTPClient = &http.Client{Timeout: 30 * time.Second}

var farazUpdateSMS = func(sms data.SendSMS) {
	sms.Update(sms.ID, sms)
}

func FarazSMSSendSms(messages []data.SendSMS) error {
	if len(messages) == 0 {
		return nil
	}

	var destNumbersList []string
	for _, sms := range messages {
		destNumbersList = append(destNumbersList, farazNormalizeReceptor(sms.Receptor))
	}

	requestPayload := FarazSMSSimpleRequest{
		Text:         messages[0].Message,
		Recipients:   destNumbersList,
		LineNumber:   messages[0].SenderNumber,
		NumberFormat: farazSMSNumberFmt,
	}

	res, statusCode := farazSMSPost(farazSMSSimplePath, requestPayload)
	if res == "" && statusCode == 502 {
		time.Sleep(5 * time.Second)
		go FarazSMSSendSms(messages)
		return nil
	}

	var responseJson FarazSMSResponsePayload
	err := json.Unmarshal([]byte(res), &responseJson)
	if err != nil {
		logEvent.Name = "error"
		logEvent.Data = fmt.Sprint(err)
		utils.LogEvent(logEvent)
		panic(err)
	}

	if statusCode == http.StatusOK && responseJson.Status == "success" {
		identity := ""
		if responseJson.Data != nil {
			identity = fmt.Sprint(responseJson.Data.ID)
		}
		for index := range messages {
			messages[index].Identity = identity
			messages[index].Status = 3
			messages[index].StatusText = utils.StatusText(int16(messages[index].Status))
			messages[index].SendTime = time.Now()
			messages[index].UpdatedAt = time.Now()
			farazUpdateSMS(messages[index])
		}
		logEvent.Name = "info"
		logEvent.Data = fmt.Sprint(responseJson)
		utils.LogEvent(logEvent)
	} else {
		errorMessage := responseJson.Message
		if errorMessage == "" {
			errorMessage = fmt.Sprint(responseJson)
		}
		for _, sms := range messages {
			sms.Status = 4
			sms.Error = errorMessage
			sms.StatusText = utils.StatusText(int16(sms.Status))
			sms.SendTime = time.Now()
			sms.UpdatedAt = time.Now()
			farazUpdateSMS(sms)
		}
		logEvent.Name = "warning"
		logEvent.Data = "provider error :" + fmt.Sprint(responseJson)
		utils.LogEvent(logEvent)
	}
	return nil
}

func FarazSMSSendSMSArray(messages []data.SendSMS) error {
	for _, sms := range messages {
		requestPayload := FarazSMSSimpleRequest{
			Text:         sms.Message,
			Recipients:   []string{farazNormalizeReceptor(sms.Receptor)},
			LineNumber:   sms.SenderNumber,
			NumberFormat: farazSMSNumberFmt,
		}

		res, statusCode := farazSMSPost(farazSMSSimplePath, requestPayload)
		if res == "" && statusCode == 502 {
			time.Sleep(5 * time.Second)
			go FarazSMSSendSMSArray(messages)
			return nil
		}

		var responseJson FarazSMSResponsePayload
		err := json.Unmarshal([]byte(res), &responseJson)
		if err != nil {
			logEvent.Name = "error"
			logEvent.Data = fmt.Sprint(err)
			utils.LogEvent(logEvent)
			panic(err)
		}

		if statusCode == http.StatusOK && responseJson.Status == "success" {
			if responseJson.Data != nil {
				sms.Identity = fmt.Sprint(responseJson.Data.ID)
			}
			sms.Status = 3
			sms.StatusText = utils.StatusText(int16(sms.Status))
			sms.SendTime = time.Now()
			sms.UpdatedAt = time.Now()
			farazUpdateSMS(sms)
			logEvent.Name = "info"
			logEvent.Data = fmt.Sprint(responseJson)
		} else {
			errorMessage := responseJson.Message
			if errorMessage == "" {
				errorMessage = fmt.Sprint(responseJson)
			}
			sms.Status = 4
			sms.Error = errorMessage
			sms.StatusText = utils.StatusText(int16(sms.Status))
			sms.SendTime = time.Now()
			sms.UpdatedAt = time.Now()
			farazUpdateSMS(sms)
			logEvent.Name = "warning"
			logEvent.Data = "provider error :" + fmt.Sprint(responseJson)
		}
		utils.LogEvent(logEvent)
	}
	return nil
}

func farazSMSPost(path string, payload any) (string, int) {
	body, err := json.Marshal(payload)
	if err != nil {
		logEvent.Name = "error"
		logEvent.Data = fmt.Sprint(err)
		utils.LogEvent(logEvent)
		return "", 502
	}

	baseURL := strings.TrimRight(ProviderConfig.Providers.FarazSMS.BaseUrl, "/")
	request, err := http.NewRequest(http.MethodPost, baseURL+path, bytes.NewBuffer(body))
	if err != nil {
		logEvent.Name = "error"
		logEvent.Data = fmt.Sprint(err)
		utils.LogEvent(logEvent)
		return "", 502
	}
	request.Header.Set("Api-Key", ProviderConfig.Providers.FarazSMS.ApiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	resp, err := farazHTTPClient.Do(request)
	if err != nil {
		logEvent.Name = "error"
		logEvent.Data = fmt.Sprint(err)
		utils.LogEvent(logEvent)
		return "", 502
	}
	defer resp.Body.Close()

	responseBody, _ := ioutil.ReadAll(resp.Body)
	return string(responseBody), resp.StatusCode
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
