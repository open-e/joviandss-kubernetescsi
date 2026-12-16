package rest

import (
	"context"
	"fmt"
)

func (s *RestEndpoint) GetNASVolume(ctx context.Context, pool string, vname string) (*ResourceNASVolume, RestError) {
	path := apiPath("/pools/%s/nas-volumes/%s", pool, vname)
	return readObject[ResourceNASVolume](ctx, s, path, getNASVolumeErrors, CodeOK)
}

func (s *RestEndpoint) CreateNASVolume(ctx context.Context, pool string, desc *CreateNASVolumeDescriptor) RestError {
	path := apiPath("/pools/%s/nas-volumes", pool)
	return s.request(ctx, "POST", path, desc, createNASVolumeErrors, CodeCreated, CodeOK)
}

// SetNASVolumeQuota sets the quota of a NAS volume, in bytes. The appliance
// changes only the keys it is sent, and a refused value changes nothing.
func (s *RestEndpoint) SetNASVolumeQuota(ctx context.Context, pool string, vname string, quota int64) RestError {
	path := apiPath("/pools/%s/nas-volumes/%s", pool, vname)
	data := SetNASVolumeQuotaDescriptor{Quota: fmt.Sprintf("%d", quota)}
	return s.request(ctx, "PUT", path, data, setNASVolumeQuotaErrors, CodeCreated)
}

func (s *RestEndpoint) DeleteNASVolume(ctx context.Context, pool string, nvds string) RestError {
	path := apiPath("/pools/%s/nas-volumes/%s", pool, nvds)
	return s.request(ctx, "DELETE", path, nil, deleteNASVolumeErrors, CodeNoContent)
}
