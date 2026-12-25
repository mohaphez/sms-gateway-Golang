package provider

import (
	"encoding/json"
	"log"
	"os"
	"sms-service/cmd/api/utils"
)

var logEvent utils.LogPayload

type Configuration struct {
	Providers struct {
		Rahyab struct {
			Username string
			Password string
			Company  string
			BaseUrl  string
		}
		PG struct {
			Username string
			Password string
			BaseUrl  string
		}
		Kavenegar struct {
			ApiKey  string
			BaseUrl string
		}
		HamyarSMS struct {
			Username string
			Password string
			BaseUrl  string
		}
		FarazSMS struct {
			ApiKey  string
			BaseUrl string
		}
	}
}

var ProviderConfig Configuration

func init() {
	// read config.json file
	file, err := openProviderConfig()
	if err != nil {
		log.Panic(err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	err = decoder.Decode(&ProviderConfig)
	if err != nil {
		log.Panic(err)
	}
}

func openProviderConfig() (*os.File, error) {
	candidates := []string{
		"/app/config.json",
		"config.json",
		"../config.json",
		"../../config.json",
		"../../../config.json",
	}
	var lastErr error
	for _, path := range candidates {
		file, err := os.Open(path)
		if err == nil {
			return file, nil
		}
		lastErr = err
	}
	return nil, lastErr
}
