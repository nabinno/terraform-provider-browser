package resource

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// stringType is the element type for the input/output Map(String) attributes.
func stringType() attr.Type { return types.StringType }
