package ionoscloud

import (
	"context"
	"fmt"
	"strconv"

	"github.com/ionos-cloud/terraform-provider-ionoscloud/v6/internal/serverutil"
	"github.com/ionos-cloud/terraform-provider-ionoscloud/v6/services/bundleclient"
	"github.com/ionos-cloud/terraform-provider-ionoscloud/v6/utils/constant"
	diagutil "github.com/ionos-cloud/terraform-provider-ionoscloud/v6/utils/diags"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	ionoscloud "github.com/ionos-cloud/sdk-go-bundle/products/compute/v2"
	"github.com/ionos-cloud/sdk-go-bundle/shared"
)

func resourceFirewall() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceFirewallCreate,
		ReadContext:   resourceFirewallRead,
		UpdateContext: resourceFirewallUpdate,
		DeleteContext: resourceFirewallDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceFirewallImport,
		},
		Schema: map[string]*schema.Schema{

			"name": {
				Type:     schema.TypeString,
				Optional: true,
			},

			"protocol": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(constant.FirewallProtocolEnum, false)),
			},
			"source_mac": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"source_ip": {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
			},
			"target_ip": {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
			},
			"port_range_start": {
				Type:             schema.TypeInt,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(1, 65535)),
			},

			"port_range_end": {
				Type:             schema.TypeInt,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(1, 65535)),
			},
			"icmp_type": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(serverutil.ValidateICMPValue),
			},
			"icmp_code": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(serverutil.ValidateICMPValue),
			},
			"type": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: serverutil.ValidateFirewallRuleType,
			},
			"datacenter_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			},
			"server_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			},
			"nic_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			},
			"location": {
				Type:        schema.TypeString,
				Description: "The location of the resource. This field should be used only if you are also using a file configuration and should not be configured otherwise.",
				Optional:    true,
				ForceNew:    true,
			},
		},
		Timeouts: &resourceDefaultTimeouts,
	}
}

func resourceFirewallCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	location := d.Get("location").(string)
	client, err := meta.(bundleclient.SdkBundle).NewCloudAPIClient(ctx, location)
	if err != nil {
		return diag.FromErr(err)
	}

	firewall, diags := getFirewallData(d, "", false)
	if diags != nil {
		return diags
	}
	fw, apiResponse, err := client.FirewallRulesApi.DatacentersServersNicsFirewallrulesPost(ctx, d.Get("datacenter_id").(string), d.Get("server_id").(string), d.Get("nic_id").(string)).Firewallrule(firewall).Execute()
	logApiRequestTime(apiResponse)

	if err != nil {
		requestLocation := safeLocation(apiResponse)
		return diagutil.ToDiags(d, fmt.Errorf("an error occurred while creating a firewall rule: %w", err), &diagutil.ErrorContext{RequestID: diagutil.ExtractRequestID(requestLocation), StatusCode: apiResponse.SafeStatusCode()})
	}
	d.SetId(*fw.Id)

	// Wait, catching any errors
	if errState := bundleclient.WaitForStateChange(ctx, meta, d, apiResponse, schema.TimeoutCreate); errState != nil {
		if bundleclient.IsRequestFailed(errState) {
			tflog.Debug(ctx, "firewall resource failed to be created")
			d.SetId("")
		}
		requestLocation := safeLocation(apiResponse)
		return diagutil.ToDiags(d, fmt.Errorf("an error occurred while creating a firewall rule dcID: %s server_id: %s  "+
			"nic_id: %s %s", d.Get("datacenter_id").(string), d.Get("server_id").(string), d.Get("nic_id").(string), errState), &diagutil.ErrorContext{Timeout: d.Timeout(schema.TimeoutCreate).String(), RequestID: diagutil.ExtractRequestID(requestLocation)})
	}

	return resourceFirewallRead(ctx, d, meta)
}

func resourceFirewallRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	location := d.Get("location").(string)
	client, err := meta.(bundleclient.SdkBundle).NewCloudAPIClient(ctx, location)
	if err != nil {
		return diag.FromErr(err)
	}

	fw, apiResponse, err := client.FirewallRulesApi.DatacentersServersNicsFirewallrulesFindById(ctx, d.Get("datacenter_id").(string),
		d.Get("server_id").(string), d.Get("nic_id").(string), d.Id()).Execute()
	logApiRequestTime(apiResponse)

	if err != nil {
		if httpNotFound(apiResponse) {
			tflog.Debug(ctx, "firewall rule not found", map[string]any{"datacenter_id": d.Get("datacenter_id").(string), "server_id": d.Get("server_id").(string), "rule_id": d.Id()})
			d.SetId("")
			return nil
		}
		return diagutil.ToDiags(d, fmt.Errorf("an error occurred while fetching a firewall rule dcID: %s server_id: %s  nic_id: %s ID: %s %w",
			d.Get("datacenter_id").(string), d.Get("server_id").(string), d.Get("nic_id").(string), d.Id(), err), nil)
	}

	if err := setFirewallData(d, &fw); err != nil {
		return diagutil.ToDiags(d, err, nil)
	}

	return nil
}

func resourceFirewallUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	location := d.Get("location").(string)
	client, err := meta.(bundleclient.SdkBundle).NewCloudAPIClient(ctx, location)
	if err != nil {
		return diag.FromErr(err)
	}

	firewall, diags := getFirewallData(d, "", true)
	if diags != nil {
		return diags
	}
	_, apiResponse, err := client.FirewallRulesApi.DatacentersServersNicsFirewallrulesPatch(ctx, d.Get("datacenter_id").(string), d.Get("server_id").(string), d.Get("nic_id").(string), d.Id()).Firewallrule(firewall.Properties).Execute()
	logApiRequestTime(apiResponse)

	if err != nil {
		requestLocation := safeLocation(apiResponse)
		return diagutil.ToDiags(d, fmt.Errorf("an error occurred while updating a firewall rule: %w", err), &diagutil.ErrorContext{RequestID: diagutil.ExtractRequestID(requestLocation), StatusCode: apiResponse.SafeStatusCode()})
	}

	if errState := bundleclient.WaitForStateChange(ctx, meta, d, apiResponse, schema.TimeoutUpdate); errState != nil {
		requestLocation := safeLocation(apiResponse)
		return diagutil.ToDiags(d, fmt.Errorf("error getting state change for firewall patch %w", errState), &diagutil.ErrorContext{Timeout: d.Timeout(schema.TimeoutUpdate).String(), RequestID: diagutil.ExtractRequestID(requestLocation)})
	}

	return resourceFirewallRead(ctx, d, meta)
}

func resourceFirewallDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	location := d.Get("location").(string)
	client, err := meta.(bundleclient.SdkBundle).NewCloudAPIClient(ctx, location)
	if err != nil {
		return diag.FromErr(err)
	}

	apiResponse, err := client.FirewallRulesApi.
		DatacentersServersNicsFirewallrulesDelete(
			ctx, d.Get("datacenter_id").(string),
			d.Get("server_id").(string), d.Get("nic_id").(string), d.Id()).
		Execute()

	if err != nil {
		requestLocation := safeLocation(apiResponse)
		return diagutil.ToDiags(d, fmt.Errorf("an error occurred while deleting a firewall rule: %w", err), &diagutil.ErrorContext{RequestID: diagutil.ExtractRequestID(requestLocation), StatusCode: apiResponse.SafeStatusCode()})
	}

	if errState := bundleclient.WaitForStateChange(ctx, meta, d, apiResponse, schema.TimeoutDelete); errState != nil {
		requestLocation := safeLocation(apiResponse)
		return diagutil.ToDiags(d, fmt.Errorf("error getting state change for firewall delete %w", errState), &diagutil.ErrorContext{Timeout: d.Timeout(schema.TimeoutDelete).String(), RequestID: diagutil.ExtractRequestID(requestLocation)})
	}

	d.SetId("")

	return nil
}

func resourceFirewallImport(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
	importID := d.Id()

	location, parts := splitImportID(importID, "/")
	if len(parts) != 4 {
		return nil, fmt.Errorf(
			"invalid import identifier: expected one of <location>:<datacenter-id>/<server-id>/<nic-id>/<firewall-id> "+
				"or <datacenter-id>/<server-id>/<nic-id>/<firewall-id>, got: %s", importID,
		)
	}

	if err := validateImportIDParts(parts); err != nil {
		return nil, diagutil.ToError(d, fmt.Errorf("failed validating import identifier %q: %w", importID, err), nil)
	}

	dcID := parts[0]
	serverID := parts[1]
	nicID := parts[2]
	firewallID := parts[3]

	client, err := meta.(bundleclient.SdkBundle).NewCloudAPIClient(ctx, location)
	if err != nil {
		return nil, err
	}

	fw, apiResponse, err := client.FirewallRulesApi.DatacentersServersNicsFirewallrulesFindById(ctx, dcID,
		serverID, nicID, firewallID).Execute()
	logApiRequestTime(apiResponse)

	if err != nil {
		if httpNotFound(apiResponse) {
			d.SetId("")
			return nil, diagutil.ToError(d, fmt.Errorf("unable to find firewall rule %q", firewallID), nil)
		}
		return nil, diagutil.ToError(d, fmt.Errorf("an error occurred while retrieving firewall rule %q: %w ", firewallID, err), nil)
	}

	if err := d.Set("datacenter_id", dcID); err != nil {
		return nil, diagutil.ToError(d, err, nil)
	}
	if err := d.Set("server_id", serverID); err != nil {
		return nil, diagutil.ToError(d, err, nil)
	}
	if err := d.Set("nic_id", nicID); err != nil {
		return nil, diagutil.ToError(d, err, nil)
	}
	if err := d.Set("location", location); err != nil {
		return nil, err
	}

	if err := setFirewallData(d, &fw); err != nil {
		return nil, diagutil.ToError(d, err, nil)
	}

	return []*schema.ResourceData{d}, nil
}

func getFirewallData(d *schema.ResourceData, path string, update bool) (ionoscloud.FirewallRule, diag.Diagnostics) {

	firewall := ionoscloud.FirewallRule{
		Properties: ionoscloud.FirewallruleProperties{},
	}

	if !update {
		if v, ok := d.GetOk(path + "protocol"); ok {
			vStr := v.(string)
			firewall.Properties.Protocol = &vStr
		}
	}

	if v, ok := d.GetOk(path + "name"); ok {
		vStr := v.(string)
		firewall.Properties.Name = &vStr
	}

	if v, ok := d.GetOk(path + "source_mac"); ok {
		val := v.(string)
		firewall.Properties.SourceMac.Set(&val)
	}

	if v, ok := d.GetOk(path + "source_ip"); ok {
		val := v.(string)
		firewall.Properties.SourceIp.Set(&val)
	}

	if v, ok := d.GetOk(path + "target_ip"); ok {
		val := v.(string)
		firewall.Properties.TargetIp.Set(&val)
	}

	if v, ok := d.GetOk(path + "port_range_start"); ok {
		val := int32(v.(int))
		firewall.Properties.PortRangeStart = &val
	}

	if v, ok := d.GetOk(path + "port_range_end"); ok {
		val := int32(v.(int))
		firewall.Properties.PortRangeEnd = &val
	}

	if v, ok := d.GetOk(path + "icmp_type"); ok {
		intIcmpType, err := strconv.Atoi(v.(string))
		if err != nil {
			return firewall, diagutil.ToDiags(d, fmt.Errorf("could not parse icmpTpye %s: %w", v.(string), err), nil)
		}
		tempIcmpType := int32(intIcmpType)
		firewall.Properties.IcmpType.Set(&tempIcmpType)
	}
	if v, ok := d.GetOk(path + "icmp_code"); ok {
		intIcmpCode, err := strconv.Atoi(v.(string))
		if err != nil {
			return firewall, diagutil.ToDiags(d, fmt.Errorf("could not parse icmpCode %s: %w", v.(string), err), nil)
		}
		tempIcmpCode := int32(intIcmpCode)
		firewall.Properties.IcmpCode.Set(&tempIcmpCode)
	}
	if v, ok := d.GetOk(path + "type"); ok {
		tempType := v.(string)
		firewall.Properties.Type = &tempType
	}
	return firewall, nil
}

func setFirewallData(d *schema.ResourceData, firewall *ionoscloud.FirewallRule) error {

	if firewall.Id != nil {
		d.SetId(*firewall.Id)
	}

	if firewall.Properties.Protocol != nil {
		if err := d.Set("protocol", *firewall.Properties.Protocol); err != nil {
			return fmt.Errorf("error while setting protocol property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.Name != nil {
		if err := d.Set("name", *firewall.Properties.Name); err != nil {
			return fmt.Errorf("error while setting name property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.SourceMac.IsSet() {
		if err := d.Set("source_mac", shared.ToValueDefault(firewall.Properties.SourceMac.Get())); err != nil {
			return fmt.Errorf("error while setting source_mac property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.SourceIp.IsSet() {
		if err := d.Set("source_ip", shared.ToValueDefault(firewall.Properties.SourceIp.Get())); err != nil {
			return fmt.Errorf("error while setting source_ip property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.TargetIp.IsSet() {
		if err := d.Set("target_ip", shared.ToValueDefault(firewall.Properties.TargetIp.Get())); err != nil {
			return fmt.Errorf("error while setting target_ip property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.PortRangeStart != nil {
		if err := d.Set("port_range_start", *firewall.Properties.PortRangeStart); err != nil {
			return fmt.Errorf("error while setting port_range_start property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.PortRangeEnd != nil {
		if err := d.Set("port_range_end", *firewall.Properties.PortRangeEnd); err != nil {
			return fmt.Errorf("error while setting port_range_end property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.IcmpType.IsSet() && firewall.Properties.IcmpType.Get() != nil {
		if err := d.Set("icmp_type", strconv.Itoa(int(*firewall.Properties.IcmpType.Get()))); err != nil {
			return fmt.Errorf("error while setting icmp_type property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.IcmpCode.IsSet() && firewall.Properties.IcmpCode.Get() != nil {
		if err := d.Set("icmp_code", strconv.Itoa(int(*firewall.Properties.IcmpCode.Get()))); err != nil {
			return fmt.Errorf("error while setting icmp_code property for firewall %s: %w", d.Id(), err)
		}
	}

	if firewall.Properties.Type != nil {
		if err := d.Set("type", *firewall.Properties.Type); err != nil {
			return fmt.Errorf("error while setting type property for firewall %s: %w", d.Id(), err)
		}
	}
	return nil
}
