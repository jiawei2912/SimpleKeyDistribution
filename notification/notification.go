package notification

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
)

// SendWebhookNotification sends a notification to the configured webhook
// URL. It returns an error message, or an empty string on success.
func SendWebhookNotification(message, status string) string {
	var errMsg string

	// The Python version calls get_config() here to read the validated
	// settings.
	cfg, _, err := config.GetManager().GetConfig()
	if err != nil {
		return fmt.Sprintf("Error loading configuration for webhook: %v", err)
	}

	webhookURL := cfg.Webhook.WebhookURL.String()
	if webhookURL == "" {
		// The Python version reaches this state when the webhook is
		// enabled but no URL is set; report it instead of panicking.
		return "Webhook URL not provided."
	}

	payload := map[string]any{
		"hostname": cfg.Webhook.HostName,
		"message":  message,
	}
	if status != "" {
		payload["status"] = status
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf("Error occurred while sending webhook: %v", err)
	}

	resp, err := http.Post(webhookURL, "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Sprintf("URL error occurred while sending webhook: %v", err)
	}
	defer resp.Body.Close()

	// urlopen raises HTTPError for status codes >= 400 and only returns
	// for other codes, in which case the Python version requires 200.
	if resp.StatusCode >= 400 {
		errMsg = fmt.Sprintf("HTTP error occurred while sending webhook: %d %s",
			resp.StatusCode, http.StatusText(resp.StatusCode))
	} else if resp.StatusCode != 200 {
		errMsg = fmt.Sprintf("Failed to send webhook notification. Status code: %d", resp.StatusCode)
	}

	return errMsg
}
