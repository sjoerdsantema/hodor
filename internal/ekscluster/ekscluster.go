// Package ekscluster lists and describes EKS clusters with role
// credentials hodor already holds.
package ekscluster

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/smithy-go"
	"github.com/sjoerdsantema/hodor/internal/creds"
)

// Info is what a kubeconfig entry needs from DescribeCluster.
type Info struct {
	Name     string
	ARN      string
	Endpoint string
	CAData   string
}

// Client calls EKS in one region as one role.
type Client struct {
	eks    *eks.Client
	region string
}

// New returns a client for region using c.
func New(region string, c creds.Credentials) *Client {
	provider := aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{
			AccessKeyID:     c.AccessKeyID,
			SecretAccessKey: c.SecretAccessKey,
			SessionToken:    c.SessionToken,
			CanExpire:       !c.Expiration.IsZero(),
			Expires:         c.Expiration,
			Source:          "hodor",
		}, nil
	})
	return &Client{
		eks:    eks.New(eks.Options{Region: region, Credentials: aws.NewCredentialsCache(provider)}),
		region: region,
	}
}

// List returns the cluster names in the region, sorted.
func (c *Client) List(ctx context.Context) ([]string, error) {
	var names []string
	p := eks.NewListClustersPaginator(c.eks, &eks.ListClustersInput{})
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, wrap("listing EKS clusters", c.region, err)
		}
		names = append(names, page.Clusters...)
	}
	sort.Strings(names)
	return names, nil
}

// Describe returns the endpoint and CA of the named cluster.
func (c *Client) Describe(ctx context.Context, name string) (Info, error) {
	out, err := c.eks.DescribeCluster(ctx, &eks.DescribeClusterInput{Name: aws.String(name)})
	if err != nil {
		return Info{}, wrap("describing EKS cluster "+name, c.region, err)
	}
	cl := out.Cluster
	if cl == nil || aws.ToString(cl.Endpoint) == "" {
		return Info{}, fmt.Errorf("EKS cluster %s in %s has no endpoint yet (still creating?)", name, c.region)
	}
	info := Info{Name: name, ARN: aws.ToString(cl.Arn), Endpoint: aws.ToString(cl.Endpoint)}
	if cl.CertificateAuthority != nil {
		info.CAData = aws.ToString(cl.CertificateAuthority.Data)
	}
	return info, nil
}

// IsAccessDenied reports whether err is an authorization failure, as
// opposed to a network or service error.
func IsAccessDenied(err error) bool {
	var ae smithy.APIError
	if !errors.As(err, &ae) {
		return false
	}
	switch ae.ErrorCode() {
	case "AccessDeniedException", "AccessDenied", "UnauthorizedOperation", "UnrecognizedClientException":
		return true
	}
	return false
}

func wrap(what, region string, err error) error {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		return fmt.Errorf("%s in %s: %s: %w", what, region, ae.ErrorCode(), err)
	}
	return fmt.Errorf("%s in %s: %w", what, region, err)
}
