package selectel

import (
	"context"
	"testing"

	domainsV2 "github.com/selectel/domains-go/pkg/v2"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewConfigForDNS_setupDefaultValues(t *testing.T) {
	t.Parallel()
	cfg, err := NewConfigForDNS()
	require.NoError(t, err)

	assert.Equal(t, defaultBaseURL, cfg.BaseURL)
	assert.Equal(t, defaultHTTPTimeout, cfg.HTTPTimeout)
	assert.Equal(t, minTTL, cfg.TTL)
}

func TestNewDNSProviderConfig_BadTTL(t *testing.T) {
	t.Parallel()
	testTTL := 59
	config, err := NewConfigForDNS()
	require.NoError(t, err)

	config.TTL = testTTL

	_, err = NewDNSProviderFromConfig(config)
	assert.ErrorIs(t, err, errTTLMustBeGreaterOrEqualsMinTTL)
}

// stubDNSClient answers zone and rrset lookups; every other method panics, so a
// test fails loudly if CleanUp starts touching the API in an unexpected way.
type stubDNSClient struct {
	domainsV2.Client
	zones  []*domainsV2.Zone
	rrsets []*domainsV2.RRSet
}

func (client *stubDNSClient) ListZones(ctx context.Context, opts *map[string]string) (domainsV2.Listable[domainsV2.Zone], error) {
	return domainsV2.List[domainsV2.Zone]{Count: len(client.zones), Items: client.zones}, nil
}

func (client *stubDNSClient) ListRRSets(ctx context.Context, zoneID string, opts *map[string]string) (domainsV2.Listable[domainsV2.RRSet], error) {
	return domainsV2.List[domainsV2.RRSet]{Count: len(client.rrsets), Items: client.rrsets}, nil
}

// TestCleanUp_RecordAlreadyGone verifies the webhook treats an absent rrset as a
// successful cleanup.
//
// A rrset can disappear before CleanUp runs: a concurrent CleanUp for the same
// TXT name deletes it (see the race in the upstream issues), or it was removed
// manually. Returning an error then leaves the challenge finalizer in place and
// cert-manager retries the cleanup forever, so the Challenge never goes away and
// the Certificate stays not Ready.
func TestCleanUp_RecordAlreadyGone(t *testing.T) {
	t.Parallel()

	provider := &DNSProvider{
		config: &Config{TTL: minTTL},
		dnsClient: &stubDNSClient{
			zones:  []*domainsV2.Zone{{ID: "zone-id", Name: "example.com."}},
			rrsets: nil, // the TXT record is already gone
		},
	}

	err := provider.CleanUp("example.com", "_acme-challenge.example.com", "challenge-value")

	require.NoError(t, err)
}
