package spine

import (
	"fmt"
	"sync"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

type Feature struct {
	address *model.FeatureAddressType
	ftype   model.FeatureTypeType
	role    model.RoleType

	// a repeated discovery changes these while other goroutines read them
	infoMux     sync.RWMutex
	description *model.DescriptionType                         // guarded by infoMux
	operations  map[model.FunctionType]api.OperationsInterface // guarded by infoMux, replaced and never changed
}

var _ api.FeatureInterface = (*Feature)(nil)

func NewFeature(address *model.FeatureAddressType, ftype model.FeatureTypeType, role model.RoleType) *Feature {
	res := &Feature{
		address: address,
		ftype:   ftype,
		role:    role,
	}

	return res
}

func (r *Feature) Address() *model.FeatureAddressType {
	return r.address
}

func (r *Feature) Type() model.FeatureTypeType {
	return r.ftype
}

func (r *Feature) Role() model.RoleType {
	return r.role
}

func (r *Feature) Operations() map[model.FunctionType]api.OperationsInterface {
	r.infoMux.RLock()
	defer r.infoMux.RUnlock()

	return r.operations
}

func (r *Feature) Description() *model.DescriptionType {
	r.infoMux.RLock()
	defer r.infoMux.RUnlock()

	return r.description
}

func (r *Feature) SetDescription(d *model.DescriptionType) {
	r.infoMux.Lock()
	defer r.infoMux.Unlock()

	r.description = d
}

func (r *Feature) SetDescriptionString(s string) {
	r.SetDescription(util.Ptr(model.DescriptionType(s)))
}

func (r *Feature) String() string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf("Id: %d (%s)", *r.Address().Feature, string(r.ftype))
}

func featureAddressType(id uint, entityAddress *model.EntityAddressType) *model.FeatureAddressType {
	res := model.FeatureAddressType{
		Device:  entityAddress.Device,
		Entity:  entityAddress.Entity,
		Feature: util.Ptr(model.AddressFeatureType(id)),
	}

	return &res
}
