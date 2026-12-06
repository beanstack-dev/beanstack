package provider

import (
	"context"
	"os"
	client2 "provider/internal/client"
	"provider/internal/resources"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &BeanstackProvider{}

func New() provider.Provider {
	return &BeanstackProvider{}
}

type BeanstackProvider struct{}

type BeanstackProviderModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
}

func (p *BeanstackProvider) Metadata(
	_ context.Context,
	_ provider.MetadataRequest,
	resp *provider.MetadataResponse,
) {
	resp.TypeName = "beanstack"
	resp.Version = "0.1.0"
}

func (p *BeanstackProvider) Schema(
	_ context.Context,
	_ provider.SchemaRequest,
	resp *provider.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "Beanstack control plane API endpoint, as host:port. Falls back to the BEANSTACK_ENDPOINT environment variable.",
			},
		},
	}
}

func (p *BeanstackProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg BeanstackProviderModel

	diags := req.Config.Get(ctx, &cfg)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	if cfg.Endpoint.IsUnknown() {
		resp.Diagnostics.AddError(
			"Unknown Beanstack Endpoint",
			"endpoint must be a known value at plan time, it cannot be derived from a resource attribute.",
		)

		return
	}

	endpoint := cfg.Endpoint.ValueString()
	if endpoint == "" {
		endpoint = os.Getenv("BEANSTACK_ENDPOINT")
	}

	if endpoint == "" {
		resp.Diagnostics.AddError(
			"Missing Beanstack Endpoint",
			"Set the endpoint provider attribute or the BEANSTACK_ENDPOINT environment variable.",
		)

		return
	}

	client, err := client2.NewBeanstackClient(endpoint)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create Beanstack client",
			err.Error(),
		)

		return
	}

	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *BeanstackProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		resources.NewInstanceDataSource,
		resources.NewNetworkDataSource,
		resources.NewPoolDataSource,
		resources.NewVipDataSource,
		resources.NewVolumeDataSource,
	}
}

func (p *BeanstackProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		resources.NewInstanceResource,
		resources.NewNetworkResource,
		resources.NewPoolResource,
		resources.NewVipResource,
		resources.NewVipAttachmentResource,
		resources.NewVolumeResource,
	}
}
