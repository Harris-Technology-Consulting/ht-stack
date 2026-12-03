package hts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type linearTeam struct {
	ID   string
	Name string
}

const linearGraphQLURL = "https://api.linear.app/graphql"
const linearTeamsQuery = `{ teams { nodes { id name } } }`

func fetchLinearTeams(apiKey string) ([]linearTeam, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, htsErr("Linear API key is empty", "create one at Linear → Settings → API", 1)
	}
	payload, _ := json.Marshal(map[string]string{"query": linearTeamsQuery})
	req, err := http.NewRequest(http.MethodPost, linearGraphQLURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", apiKey)

	client := &http.Client{Timeout: networkTimeout(20 * time.Second)}
	res, err := client.Do(req)
	if err != nil {
		return nil, htsErr("could not reach Linear", err.Error()+" ("+timeoutHint+")", 1)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, htsErr("Linear API returned "+fmt.Sprintf("%d", res.StatusCode), snippet(body), 1)
	}
	teams, err := parseLinearTeamsJSON(body)
	if err != nil {
		return nil, err
	}
	if len(teams) == 0 {
		return nil, htsErr("no Linear teams on this key", "create a team in Linear, then retry", 1)
	}
	return teams, nil
}

func parseLinearTeamsJSON(body []byte) ([]linearTeam, error) {
	var parsed struct {
		Data *struct {
			Teams struct {
				Nodes []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"nodes"`
			} `json:"teams"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, htsErr("could not parse Linear response", snippet(body), 1)
	}
	if len(parsed.Errors) > 0 {
		return nil, htsErr("Linear API error", parsed.Errors[0].Message, 1)
	}
	if parsed.Data == nil {
		return nil, htsErr("Linear response missing data", snippet(body), 1)
	}
	var out []linearTeam
	for _, n := range parsed.Data.Teams.Nodes {
		if n.ID == "" {
			continue
		}
		name := n.Name
		if name == "" {
			name = n.ID
		}
		out = append(out, linearTeam{ID: n.ID, Name: name})
	}
	return out, nil
}

// snippet shortens a raw response body for an error hint, so a wall of HTML or JSON does not bury
// the one line a person needs.
func snippet(body []byte) string {
	s := strings.Join(strings.Fields(string(body)), " ")
	const max = 200
	if len(s) > max {
		s = s[:max] + "…"
	}
	return s
}
