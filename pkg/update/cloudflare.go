package update

import (
	"context"
	"fmt"

	cloudflare "github.com/cloudflare/cloudflare-go"
	"github.com/els0r/dynip-ng/pkg/cfg"
	"github.com/els0r/telemetry/logging"
)

// CloudFlareUpdate communicates with the cloudflare API to change records
type CloudFlareUpdate struct {
	api CloudflareAPI
	cfg *cfg.CloudflareAPI
}

// CloudflareAPI allows us to decouple the third-party CloudFlare API implementation.
// This is useful for mocking the cloudflare api for testing.
type CloudflareAPI interface {
	ZoneIDByName(string) (string, error)
	ListDNSRecords(context.Context, *cloudflare.ResourceContainer, cloudflare.ListDNSRecordsParams) ([]cloudflare.DNSRecord, *cloudflare.ResultInfo, error)
	UpdateDNSRecord(context.Context, *cloudflare.ResourceContainer, cloudflare.UpdateDNSRecordParams) (cloudflare.DNSRecord, error)
}

// CFOption allows to modify the cloudflare updater
type CFOption func(c *CloudFlareUpdate)

// WithCFAPI allows to pass another API than the default one
func WithCFAPI(api CloudflareAPI) CFOption {
	return func(c *CloudFlareUpdate) {
		c.api = api
	}
}

// NewCloudFlareUpdate returns a new cloudflare updater
func NewCloudFlareUpdate(cfg *cfg.CloudflareAPI, opts ...CFOption) (*CloudFlareUpdate, error) {
	c := new(CloudFlareUpdate)

	// store zone and record update config
	c.cfg = cfg

	// Construct a new API object
	var err error
	if cfg.Access.Token != "" {
		c.api, err = cloudflare.NewWithAPIToken(cfg.Access.Token)
	} else {
		c.api, err = cloudflare.New(cfg.Access.Key, cfg.Access.Email)
	}
	if err != nil {
		return nil, err
	}

	// apply functional options
	for _, opt := range opts {
		opt(c)
	}

	return c, nil
}

// Name returns a human-readable identifier for the updater
func (c *CloudFlareUpdate) Name() string {
	return "cloudflare updater"
}

// Update changes the record from the config in Cloudflare to `ip`
func (c *CloudFlareUpdate) Update(ctx context.Context, IP string) error {
	logger := logging.FromContext(ctx)

	// update counters
	recordsUpdated := 0
	currentUpdateCount := 0

	for name, zoneCfg := range c.cfg.Zones {
		logger.Debug("updating Cloudflare zone", "zone", name)

		// Fetch the zone ID
		zoneID, err := c.api.ZoneIDByName(name)
		if err != nil {
			return err
		}

		// Fetch all records for a zone
		recs, _, err := c.api.ListDNSRecords(ctx, cloudflare.ZoneIdentifier(zoneID), cloudflare.ListDNSRecordsParams{})
		if err != nil {
			return err
		}

		recordToUpdate := name
		if zoneCfg.Record != "" {
			recordToUpdate = zoneCfg.Record + "." + name
		}

		for _, r := range recs {
			// only take the A record
			if r.Type == "A" {

				// update if it is the IP address record
				if r.Name == recordToUpdate {

					tags := r.Tags
					if tags == nil {
						tags = []string{}
					}

					// set to new IP address
					params := cloudflare.UpdateDNSRecordParams{
						ID:      r.ID,
						Type:    "A",
						Name:    r.Name,
						Content: IP,
						TTL:     r.TTL,
						Proxied: r.Proxied,
						Tags:    tags,
					}

					_, err = c.api.UpdateDNSRecord(ctx, cloudflare.ZoneIdentifier(zoneID), params)
					if err != nil {
						return err
					}
					logger.Debug("updated A record", "record", recordToUpdate, "ip", IP)
					recordsUpdated++
				}
			}
		}

		// check if the records update was completed
		if recordsUpdated == currentUpdateCount {
			return fmt.Errorf("record %q was not found", recordToUpdate)
		}
		currentUpdateCount = recordsUpdated
	}
	logger.Debug("updated Cloudflare records", "records_updated", recordsUpdated)
	return nil
}
