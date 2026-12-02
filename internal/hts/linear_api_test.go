package hts

import "testing"

func TestParseLinearTeamsJSON(t *testing.T) {
	raw := []byte(`{
	  "data": {
	    "teams": {
	      "nodes": [
	        {"id": "team-1", "name": "Eng"},
	        {"id": "team-2", "name": "Ops"}
	      ]
	    }
	  }
	}`)
	teams, err := parseLinearTeamsJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(teams) != 2 || teams[0].ID != "team-1" || teams[0].Name != "Eng" {
		t.Fatalf("%+v", teams)
	}
}

func TestParseLinearTeamsJSONError(t *testing.T) {
	raw := []byte(`{"errors":[{"message":"Authentication required"}]}`)
	_, err := parseLinearTeamsJSON(raw)
	if err == nil {
		t.Fatal("expected error")
	}
}
