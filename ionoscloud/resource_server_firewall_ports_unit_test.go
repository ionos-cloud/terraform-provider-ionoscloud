package ionoscloud

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// An imported inline rule without ports is read back as 0, so the generated config holds 0.
func TestInlineFirewallPortRangeAcceptsZero(t *testing.T) {
	resources := map[string]func() *schema.Resource{
		"server":      resourceServer,
		"vcpu_server": resourceVCPUServer,
		"cube_server": resourceCubeServer,
		"gpu_server":  resourceGPUServer,
	}
	for name, r := range resources {
		nic := r().Schema["nic"].Elem.(*schema.Resource)
		firewall := nic.Schema["firewall"].Elem.(*schema.Resource)
		for _, field := range []string{"port_range_start", "port_range_end"} {
			validate := firewall.Schema[field].ValidateDiagFunc
			for value, wantErr := range map[int]bool{0: false, 1: false, 65534: false, -1: true, 65535: true} {
				diags := validate(value, cty.GetAttrPath(field))
				if diags.HasError() != wantErr {
					t.Errorf("%s %s = %d: error = %v, want error %v", name, field, value, diags.HasError(), wantErr)
				}
			}
		}
	}
}
