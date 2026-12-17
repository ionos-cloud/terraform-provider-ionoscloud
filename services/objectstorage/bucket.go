package objectstorage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/types"
	objstorage "github.com/ionos-cloud/sdk-go-bundle/products/objectstorage/v2"

	tftags "github.com/ionos-cloud/terraform-provider-ionoscloud/v6/internal/tags"
)

// BucketModel is used to represent a bucket.
type BucketModel struct {
	Name              types.String   `tfsdk:"name"`
	Region            types.String   `tfsdk:"region"`
	ObjectLockEnabled types.Bool     `tfsdk:"object_lock_enabled"`
	ForceDestroy      types.Bool     `tfsdk:"force_destroy"`
	Timeouts          timeouts.Value `tfsdk:"timeouts"`
	Tags              types.Map      `tfsdk:"tags"`
	ID                types.String   `tfsdk:"id"`
}

// BucketDataSourceModel is used to represent a bucket for a data source.
type BucketDataSourceModel struct {
	Name   types.String `tfsdk:"name"`
	Region types.String `tfsdk:"region"`
}

// CreateBucket sends the POST request that creates a new bucket. It does not wait for the bucket to
// become available and does not create tags; use WaitForBucketReady and CreateBucketTagsFromMap for
// those steps.
func (c *Client) CreateBucket(ctx context.Context, name, location types.String, objectLock types.Bool) error {
	if err := c.ChangeConfigURL(location.ValueString()); err != nil {
		return fmt.Errorf("failed to set config URL while creating bucket: %w", err)
	}
	createBucketConfig := objstorage.CreateBucketConfiguration{
		LocationConstraint: location.ValueStringPointer(),
	}

	if _, err := c.client.BucketsApi.CreateBucket(ctx, name.ValueString()).
		CreateBucketConfiguration(createBucketConfig).
		XAmzBucketObjectLockEnabled(objectLock.ValueBool()).
		Execute(); err != nil {
		return fmt.Errorf("failed to create bucket: %w", err)
	}

	return nil
}

// WaitForBucketReady waits until the bucket created by CreateBucket becomes available.
func (c *Client) WaitForBucketReady(ctx context.Context, name, location types.String, timeout time.Duration) error {
	if err := c.ChangeConfigURL(location.ValueString()); err != nil {
		return fmt.Errorf("failed to set config URL while waiting for bucket creation: %w", err)
	}
	if err := backoff.Retry(func() error {
		return c.bucketExistsCheck(ctx, name.ValueString())
	}, backoff.NewExponentialBackOff(backoff.WithMaxElapsedTime(timeout))); err != nil {
		return fmt.Errorf("failed to wait for bucket creation: %w", err)
	}

	return nil
}

// CreateBucketTagsFromMap creates the given tags (as a Terraform map) for a bucket.
func (c *Client) CreateBucketTagsFromMap(ctx context.Context, name, location string, tags types.Map) error {
	return c.CreateBucketTags(ctx, name, location, tftags.NewFromMap(tags))
}

// GetBucket retrieves a bucket.
func (c *Client) GetBucket(ctx context.Context, name types.String, location types.String) (*BucketModel, bool, error) {
	err := c.ChangeConfigURL(location.ValueString())
	if err != nil {
		return nil, false, fmt.Errorf("failed to get bucket: %w", err)
	}
	resp, err := c.client.BucketsApi.HeadBucket(ctx, name.ValueString()).Execute()
	if resp.HttpNotFound() {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("failed to get bucket: %w", err)
	}

	retrievedLocation, err := c.GetBucketLocation(ctx, name)
	if err != nil {
		return nil, true, err
	}

	lock, err := c.GetObjectLockEnabled(ctx, name)
	if err != nil {
		return nil, true, err
	}

	tags, err := c.ListBucketTags(ctx, name.ValueString())
	if err != nil {
		return nil, true, err
	}

	tagsMap, err := tags.ToMap(ctx)
	if err != nil {
		return nil, true, err
	}

	return &BucketModel{
		Name:              name,
		Region:            retrievedLocation,
		ObjectLockEnabled: lock,
		Tags:              tagsMap,
	}, true, nil
}

// GetBucketForDataSource retrieves a bucket for a data source.
func (c *Client) GetBucketForDataSource(ctx context.Context, name types.String) (*BucketDataSourceModel, bool, error) {
	location, err := c.GetBucketLocation(ctx, name)
	if err != nil {
		if strings.Contains(err.Error(), "404 Not Found") {
			return nil, false, nil
		}
		return nil, true, err
	}

	return &BucketDataSourceModel{
		Name:   name,
		Region: location,
	}, true, nil
}

// DeleteBucket deletes a bucket.
func (c *Client) DeleteBucket(ctx context.Context, name types.String, objectLockEnabled, forceDestroy types.Bool, location types.String, timeout time.Duration) error {
	err := c.ChangeConfigURL(location.ValueString())
	if err != nil {
		return fmt.Errorf("failed to delete bucket: %w", err)
	}
	apiResponse, err := c.client.BucketsApi.DeleteBucket(ctx, name.ValueString()).Execute()
	if apiResponse.HttpNotFound() {
		return nil
	}

	if isBucketNotEmptyError(ctx, err) && forceDestroy.ValueBool() {
		if _, err = c.EmptyBucket(ctx, name.ValueString(), objectLockEnabled.ValueBool()); err != nil {
			return fmt.Errorf("failed to empty bucket: %w", err)
		}

		return c.DeleteBucket(ctx, name, objectLockEnabled, forceDestroy, location, timeout)
	}

	if err != nil {
		return err
	}

	backOff := backoff.NewExponentialBackOff(backoff.WithMaxElapsedTime(timeout))
	err = backoff.Retry(func() error {
		return c.bucketDeletedCheck(ctx, name.ValueString())
	}, backOff)

	if err != nil {
		return fmt.Errorf("failed to wait for bucket deletion: %w", err)
	}

	return nil
}

// GetBucketLocation retrieves the location of a bucket.
func (c *Client) GetBucketLocation(ctx context.Context, name types.String) (types.String, error) {
	output, _, err := c.client.BucketsApi.GetBucketLocation(ctx, name.ValueString()).Execute()
	if err != nil {
		return types.StringNull(), fmt.Errorf("failed to get bucket location: %w", err)
	}

	return types.StringPointerValue(output.LocationConstraint), nil
}

func (c *Client) bucketDeletedCheck(ctx context.Context, name string) error {
	apiResponse, err := c.client.BucketsApi.HeadBucket(ctx, name).Execute()
	if apiResponse.HttpNotFound() {
		return nil
	}

	if err != nil {
		return backoff.Permanent(fmt.Errorf("failed to check if bucket exists: %w", err))
	}

	return fmt.Errorf("bucket still exists")
}

func (c *Client) bucketExistsCheck(ctx context.Context, name string) error {
	apiResponse, err := c.client.BucketsApi.HeadBucket(ctx, name).Execute()
	if apiResponse.HttpNotFound() {
		return fmt.Errorf("bucket not found")
	}

	if err != nil {
		return backoff.Permanent(fmt.Errorf("failed to check if bucket exists: %w", err))
	}

	return nil
}

// ListBuckets lists all buckets.
func (c *Client) ListBuckets(ctx context.Context) ([]objstorage.Bucket, error) {
	output, _, err := c.client.BucketsApi.ListBuckets(ctx).Execute()
	if err != nil {
		return nil, fmt.Errorf("failed to list buckets: %w", err)
	}
	return output.GetBuckets(), nil
}
