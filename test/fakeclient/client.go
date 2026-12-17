/*
Copyright 2026 Thurgauer Kantonalbank

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package fakeclient provides in-memory workload reads and patches for tests.
package fakeclient

import (
	"context"
	"fmt"
	"reflect"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
)

// workloadClient delegates Kubernetes actions to the client-go object tracker.
type workloadClient struct {
	client.Client
	scheme *runtime.Scheme
	react  testing.ReactionFunc
}

// New seeds an in-memory client with the supplied objects.
func New(s *runtime.Scheme, objects ...client.Object) client.Client {
	if s == nil {
		s = scheme.Scheme
	}

	tracker := testing.NewObjectTracker(s, serializer.NewCodecFactory(s).UniversalDecoder())
	for _, obj := range objects {
		if err := tracker.Add(obj); err != nil {
			panic(err)
		}
	}

	return &workloadClient{
		scheme: s,
		react:  testing.ObjectReaction(tracker),
	}
}

// resource resolves the API resource for a built-in workload.
func (c *workloadClient) resource(obj client.Object) (schema.GroupVersionResource, error) {
	gvk, err := apiutil.GVKForObject(obj, c.scheme)
	if err != nil {
		return schema.GroupVersionResource{}, err
	}

	resource, _ := meta.UnsafeGuessKindToResource(gvk)
	return resource, nil
}

// Get reads a workload by namespace and name.
func (c *workloadClient) Get(_ context.Context, key client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	resource, err := c.resource(obj)
	if err != nil {
		return err
	}

	return c.run(testing.NewGetAction(resource, key.Namespace, key.Name), obj)
}

// Patch applies the generated patch to the stored workload.
func (c *workloadClient) Patch(_ context.Context, obj client.Object, patch client.Patch, _ ...client.PatchOption) error {
	resource, err := c.resource(obj)
	if err != nil {
		return err
	}

	data, err := patch.Data(obj)
	if err != nil {
		return err
	}

	return c.run(testing.NewPatchAction(resource, obj.GetNamespace(), obj.GetName(), patch.Type(), data), obj)
}

// run copies the tracker response into the caller's object.
func (c *workloadClient) run(action testing.Action, obj client.Object) error {
	handled, result, err := c.react(action)
	if err != nil {
		return err
	}
	if !handled || reflect.TypeOf(result) != reflect.TypeOf(obj) {
		return fmt.Errorf("unexpected %s response %T for %T", action.GetVerb(), result, obj)
	}

	reflect.ValueOf(obj).Elem().Set(reflect.ValueOf(result).Elem())
	return nil
}
