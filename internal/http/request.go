package http

import (
	"io"
	"net/http"
	"encoding/json"
)

func SendRequest(url string) (io.ReadCloser,error) {
	response, err := http.Get(url)

	if err != nil {
		return nil, err
	}

	return response.Body, nil
}

func GetTextContent(body io.ReadCloser) (string, error) {
	defer body.Close()

	data, err := io.ReadAll(body)
	
	if err != nil {
		return "", err
	}

	return string(data), nil
}

func GetJSONContent[T any](body io.ReadCloser) (T, error) {
	defer body.Close()

	var result T
	err := json.NewDecoder(body).Decode(&result)

	return result, err
}