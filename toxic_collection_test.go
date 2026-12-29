package toxiproxy

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Shopify/toxiproxy/v2/stream"
	"github.com/Shopify/toxiproxy/v2/toxics"
)

type hostsToxic struct {
	Hosts []string          `json:"hosts"`
	Tags  map[string]string `json:"tags"`
}

func (t *hostsToxic) Pipe(stub *toxics.ToxicStub) {
	new(toxics.NoopToxic).Pipe(stub)
}

func (t *hostsToxic) Validate() error {
	if len(t.Hosts) > 2 {
		return errors.New("at most 2 hosts are allowed")
	}
	return nil
}

func TestUpdateToxicJsonDoesNotShareStateWithLiveToxic(t *testing.T) {
	collection := NewToxicCollection(nil)
	original := &hostsToxic{
		Hosts: []string{"a", "b"},
		Tags:  map[string]string{"x": "1"},
	}
	collection.chainAddToxic(&toxics.ToxicWrapper{
		Toxic:     original,
		Name:      "hosts",
		Type:      "hosts",
		Direction: stream.Downstream,
		Toxicity:  1,
	})

	_, err := collection.UpdateToxicJson("hosts", strings.NewReader(
		`{"attributes":{"hosts":["evil","b","c"],"tags":{"y":"2"}}}`,
	))
	var apiErr *ApiError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("Expected 400 API error, got %v", err)
	}

	expectedHosts := []string{"a", "b"}
	expectedTags := map[string]string{"x": "1"}
	if !reflect.DeepEqual(original.Hosts, expectedHosts) ||
		!reflect.DeepEqual(original.Tags, expectedTags) {
		t.Fatalf("Rejected update modified live toxic: %+v", original)
	}

	_, err = collection.UpdateToxicJson("hosts", strings.NewReader(
		`{"attributes":{"hosts":["c"]},"toxicity":1}`,
	))
	if err != nil {
		t.Fatal("Expected valid update to succeed:", err)
	}

	if !reflect.DeepEqual(original.Hosts, expectedHosts) {
		t.Fatalf("Accepted update modified previous toxic: %+v", original)
	}
	updated := collection.GetToxic("hosts").Toxic.(*hostsToxic)
	if !reflect.DeepEqual(updated.Hosts, []string{"c"}) ||
		!reflect.DeepEqual(updated.Tags, expectedTags) {
		t.Fatalf("Unexpected attributes after update: %+v", updated)
	}
}

func TestAddToxicJsonRejectsInvalidToxicityAndAttributes(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"negative toxicity", `{"name":"t1","type":"latency","toxicity":-0.1,"attributes":{"latency":10}}`},
		{"toxicity above 1", `{"name":"t2","type":"latency","toxicity":1.5,"attributes":{"latency":10}}`},
		{"negative timeout", `{"name":"t3","type":"timeout","attributes":{"timeout":-100}}`},
		{"negative slicer delay", `{"name":"t4","type":"slicer","attributes":{"average_size":10,"size_variation":1,"delay":-5}}`},
		{"packet_loss rate below 0", `{"name":"t5","type":"packet_loss","attributes":{"loss_rate":-0.1}}`},
		{"packet_loss rate above 1", `{"name":"t6","type":"packet_loss","attributes":{"loss_rate":1.1}}`},
		{"packet_loss correlation below 0", `{"name":"t7","type":"packet_loss","attributes":{"correlation":-0.1}}`},
		{"packet_loss correlation above 1", `{"name":"t8","type":"packet_loss","attributes":{"correlation":1.5}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			collection := NewToxicCollection(nil)
			_, err := collection.AddToxicJson(strings.NewReader(tc.body))
			var apiErr *ApiError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request, got %v", err)
			}
		})
	}
}

func TestUpdateToxicJsonRejectsInvalidToxicity(t *testing.T) {
	collection := NewToxicCollection(nil)
	if _, err := collection.AddToxicJson(strings.NewReader(
		`{"name":"lat","type":"latency","toxicity":0.5,"attributes":{"latency":10}}`,
	)); err != nil {
		t.Fatal(err)
	}

	for _, body := range []string{`{"toxicity":-0.5}`, `{"toxicity":2.0}`} {
		_, err := collection.UpdateToxicJson("lat", strings.NewReader(body))
		var apiErr *ApiError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
			t.Fatalf("body %s: expected 400 Bad Request, got %v", body, err)
		}
	}
}
