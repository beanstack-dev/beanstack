package main

import (
	"context"
	client2 "provider/internal/client"
	"provider/internal/resources"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ provider.Provider = &BeanstackProvider{}
)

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
	ctx context.Context,
	req provider.SchemaRequest,
	resp *provider.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Required:    true,
				Description: "Beanstack control plane gRPC endpoint.",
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

	if cfg.Endpoint.IsUnknown() || cfg.Endpoint.IsNull() {
		resp.Diagnostics.AddError(
			"Missing Beanstack Endpoint",
			"The provider requires a valid gRPC endpoint.",
		)
		return
	}

	client, err := client2.NewBeanstackClient(cfg.Endpoint.ValueString())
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
	return []func() datasource.DataSource{}
}

func (p *BeanstackProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		resources.NewNetworkResource,
		resources.NewVolumeResource,
		resources.NewInstanceResource,
	}
}
