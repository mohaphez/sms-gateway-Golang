package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sms-service/data"
	"sync"
	"testing"
)

type farazCapturedRequest struct {
	Method      string
	Path        string
	APIKey      string
	ContentType string
	Accept      string
	Auth        string
	Body        FarazSMSSimpleRequest
}

func TestFarazSMSSendSmsSuccess(t *testing.T) {
	var captured farazCapturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = captureFarazRequest(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success","message":"","data":{"id":6976329,"type":"simple","status":"in-queue","metadata":{},"schedule":null}}`))
	}))
	defer server.Close()

	restore := stubFarazProvider(server.URL, "test-api-key")
	defer restore()

	var updated []data.SendSMS
	farazUpdateSMS = func(sms data.SendSMS) {
		updated = append(updated, sms)
	}

	messages := []data.SendSMS{
		{Receptor: "09120000000", SenderNumber: "90008361", Message: "hello faraz"},
		{Receptor: "+989120000001", SenderNumber: "90008361", Message: "hello faraz"},
	}

	if err := FarazSMSSendSms(messages); err != nil {
		t.Fatalf("FarazSMSSendSms returned error: %v", err)
	}

	if captured.Method != http.MethodPost {
		t.Fatalf("expected POST, got %s", captured.Method)
	}
	if captured.Path != "/ws/v1/sms/simple" {
		t.Fatalf("expected /ws/v1/sms/simple, got %s", captured.Path)
	}
	if captured.APIKey != "test-api-key" {
		t.Fatalf("expected Api-Key header, got %q", captured.APIKey)
	}
	if captured.ContentType != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", captured.ContentType)
	}
	if captured.Accept != "application/json" {
		t.Fatalf("expected Accept application/json, got %q", captured.Accept)
	}
	if captured.Auth != "" {
		t.Fatalf("did not expect Authorization header, got %q", captured.Auth)
	}
	if captured.Body.Text != "hello faraz" {
		t.Fatalf("unexpected text: %q", captured.Body.Text)
	}
	if captured.Body.LineNumber != "90008361" {
		t.Fatalf("unexpected line_number: %q", captured.Body.LineNumber)
	}
	if captured.Body.NumberFormat != "english" {
		t.Fatalf("unexpected number_format: %q", captured.Body.NumberFormat)
	}
	if len(captured.Body.Recipients) != 2 || captured.Body.Recipients[0] != "09120000000" || captured.Body.Recipients[1] != "09120000001" {
		t.Fatalf("unexpected recipients: %#v", captured.Body.Recipients)
	}
	if len(updated) != 2 {
		t.Fatalf("expected 2 updated messages, got %d", len(updated))
	}
	for _, sms := range updated {
		if sms.Identity != "6976329" {
			t.Fatalf("expected identity 6976329, got %q", sms.Identity)
		}
		if sms.Status != 3 {
			t.Fatalf("expected status 3, got %d", sms.Status)
		}
		if sms.Error != "" {
			t.Fatalf("expected empty error, got %q", sms.Error)
		}
	}
}

func TestFarazSMSSendSmsProviderError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":"error","message":"Api-Key not valid","data":null}`))
	}))
	defer server.Close()

	restore := stubFarazProvider(server.URL, "bad-key")
	defer restore()

	var updated []data.SendSMS
	farazUpdateSMS = func(sms data.SendSMS) {
		updated = append(updated, sms)
	}

	messages := []data.SendSMS{
		{Receptor: "09120000000", SenderNumber: "90008361", Message: "hello faraz"},
	}

	if err := FarazSMSSendSms(messages); err != nil {
		t.Fatalf("FarazSMSSendSms returned error: %v", err)
	}
	if len(updated) != 1 {
		t.Fatalf("expected 1 updated message, got %d", len(updated))
	}
	if updated[0].Status != 4 {
		t.Fatalf("expected status 4, got %d", updated[0].Status)
	}
	if updated[0].Error != "Api-Key not valid" {
		t.Fatalf("expected provider error message, got %q", updated[0].Error)
	}
}

func TestFarazSMSSendSMSArraySuccess(t *testing.T) {
	var mu sync.Mutex
	var bodies []FarazSMSSimpleRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured := captureFarazRequest(t, r)
		mu.Lock()
		bodies = append(bodies, captured.Body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success","message":"","data":{"id":11,"type":"simple","status":"in-queue"}}`))
	}))
	defer server.Close()

	restore := stubFarazProvider(server.URL, "test-api-key")
	defer restore()

	var updated []data.SendSMS
	farazUpdateSMS = func(sms data.SendSMS) {
		updated = append(updated, sms)
	}

	messages := []data.SendSMS{
		{Receptor: "989120000000", SenderNumber: "90008361", Message: "first"},
		{Receptor: "09120000001", SenderNumber: "90008361", Message: "second"},
	}

	if err := FarazSMSSendSMSArray(messages); err != nil {
		t.Fatalf("FarazSMSSendSMSArray returned error: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("expected 2 provider requests, got %d", len(bodies))
	}
	if bodies[0].Text != "first" || len(bodies[0].Recipients) != 1 || bodies[0].Recipients[0] != "09120000000" {
		t.Fatalf("unexpected first payload: %#v", bodies[0])
	}
	if bodies[1].Text != "second" || len(bodies[1].Recipients) != 1 || bodies[1].Recipients[0] != "09120000001" {
		t.Fatalf("unexpected second payload: %#v", bodies[1])
	}
	if len(updated) != 2 {
		t.Fatalf("expected 2 updated messages, got %d", len(updated))
	}
}

func TestFarazSMSPostNetworkError(t *testing.T) {
	restore := stubFarazProvider("http://127.0.0.1:1", "test-api-key")
	defer restore()

	body, statusCode := farazSMSPost(farazSMSSimplePath, FarazSMSSimpleRequest{
		Text:         "hello",
		Recipients:   []string{"09120000000"},
		LineNumber:   "90008361",
		NumberFormat: "english",
	})
	if body != "" {
		t.Fatalf("expected empty body on network error, got %q", body)
	}
	if statusCode != 502 {
		t.Fatalf("expected status 502, got %d", statusCode)
	}
}

func TestFarazNormalizeReceptor(t *testing.T) {
	cases := map[string]string{
		"09120000000":    "09120000000",
		"9120000000":     "09120000000",
		"989120000000":   "09120000000",
		"+989120000000":  "09120000000",
		"00989120000000": "09120000000",
	}
	for input, want := range cases {
		if got := farazNormalizeReceptor(input); got != want {
			t.Fatalf("farazNormalizeReceptor(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFarazSMSConfigLoaded(t *testing.T) {
	if ProviderConfig.Providers.FarazSMS.BaseUrl != "https://api.farazsms.com" {
		t.Fatalf("expected FarazSMS BaseUrl https://api.farazsms.com, got %q", ProviderConfig.Providers.FarazSMS.BaseUrl)
	}
}

func captureFarazRequest(t *testing.T, r *http.Request) farazCapturedRequest {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var payload FarazSMSSimpleRequest
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode body: %v body=%s", err, string(raw))
	}
	return farazCapturedRequest{
		Method:      r.Method,
		Path:        r.URL.Path,
		APIKey:      r.Header.Get("Api-Key"),
		ContentType: r.Header.Get("Content-Type"),
		Accept:      r.Header.Get("Accept"),
		Auth:        r.Header.Get("Authorization"),
		Body:        payload,
	}
}

func stubFarazProvider(baseURL string, apiKey string) func() {
	originalConfig := ProviderConfig
	originalClient := farazHTTPClient
	originalUpdate := farazUpdateSMS

	ProviderConfig.Providers.FarazSMS.BaseUrl = baseURL
	ProviderConfig.Providers.FarazSMS.ApiKey = apiKey
	farazHTTPClient = http.DefaultClient

	return func() {
		ProviderConfig = originalConfig
		farazHTTPClient = originalClient
		farazUpdateSMS = originalUpdate
	}
}
