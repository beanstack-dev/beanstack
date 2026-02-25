package main

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var (
	_ provider.Provider = &BeanstackProvider{}
)

func New() provider.Provider {
	return &BeanstackProvider{}
}

type BeanstackProvider struct{}

func (p *BeanstackProvider) Metadata(
	ctx context.Context,
	req provider.MetadataRequest,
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
				Description: "Beanstack control plane API endpoint.",
			},
		},
	}
}

func (p *BeanstackProvider) Configure(ctx context.Context, request provider.ConfigureRequest, response *provider.ConfigureResponse) {
	//TODO implement me
	panic("implement me")
}

func (p *BeanstackProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	//TODO implement me
	panic("implement me")
}

func (p *BeanstackProvider) Resources(ctx context.Context) []func() resource.Resource {
	//TODO implement me
	panic("implement me")
}
