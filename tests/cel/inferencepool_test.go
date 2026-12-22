/*
Copyright The Kubernetes Authors.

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

package main

import (
	"fmt"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	inferencev1 "sigs.k8s.io/gateway-api/apis/ai/inference/v1"
)

func TestValidateInferencePool(t *testing.T) {
	ctx := t.Context()

	baseInferencePool := inferencev1.InferencePool{
		Name:      "base-pool",
		Namespace: metav1.NamespaceDefault,
		Spec: inferencev1.InferencePoolSpec{
			TargetPorts: []inferencev1.Port{
				{Number: 8000},
			},
			Selector: inferencev1.LabelSelector{
				MatchLabels: map[inferencev1.LabelKey]inferencev1.LabelValue{
					"app": "model-server",
				},
			},
			EndpointPickerRef: &inferencev1.EndpointPickerRef{
				Name: "epp",
				Kind: "Service",
				Port: &inferencev1.Port{Number: 9002},
			},
		},
	}

	testCases := []struct {
		desc       string
		mutate     func(ip *inferencev1.InferencePool)
		wantErrors []string
	}{
		{
			desc:   "passes validation with a valid configuration",
			mutate: func(_ *inferencev1.InferencePool) {},
		},
		{
			desc: "passes validation when optional endpointPickerRef is omitted",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.EndpointPickerRef = nil
			},
		},
		{
			desc: "passes validation with appProtocol kubernetes.io/h2c",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.AppProtocol = inferencev1.AppProtocolH2C
			},
		},
		{
			desc: "fails validation with unsupported appProtocol",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.AppProtocol = inferencev1.AppProtocol("grpc")
			},
			wantErrors: []string{`Unsupported value: "grpc"`},
		},
		{
			desc: "passes validation with failureMode FailOpen",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.EndpointPickerRef.FailureMode = inferencev1.EndpointPickerFailOpen
			},
		},
		{
			desc: "fails validation with unsupported failureMode",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.EndpointPickerRef.FailureMode = inferencev1.EndpointPickerFailureMode("InvalidMode")
			},
			wantErrors: []string{`Unsupported value: "InvalidMode"`},
		},
		{
			desc: "fails validation when kind is unset (defaults to Service) and port is missing",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.EndpointPickerRef.Kind = ""
				ip.Spec.EndpointPickerRef.Port = nil
			},
			wantErrors: []string{"port is required when kind is 'Service' or unspecified (defaults to 'Service')"},
		},
		{
			desc: "fails validation when kind is explicitly Service and port is missing",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.EndpointPickerRef.Kind = "Service"
				ip.Spec.EndpointPickerRef.Port = nil
			},
			wantErrors: []string{"port is required when kind is 'Service' or unspecified (defaults to 'Service')"},
		},
		{
			desc: "passes validation when kind is a non-Service resource and port is omitted",
			mutate: func(ip *inferencev1.InferencePool) {
				customGroup := inferencev1.Group("example.com")
				ip.Spec.EndpointPickerRef.Group = &customGroup
				ip.Spec.EndpointPickerRef.Kind = "CustomPicker"
				ip.Spec.EndpointPickerRef.Port = nil
			},
		},
		{
			desc: "passes validation with multiple unique port numbers",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.TargetPorts = []inferencev1.Port{{Number: 8000}, {Number: 80}, {Number: 8081}, {Number: 443}}
			},
		},
		{
			desc: "fails validation with port numbers containing duplicates",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.TargetPorts = []inferencev1.Port{{Number: 8000}, {Number: 80}, {Number: 8000}, {Number: 443}}
			},
			wantErrors: []string{"port number must be unique"},
		},
		{
			desc: "fails validation when targetPorts is empty",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.TargetPorts = []inferencev1.Port{}
			},
			wantErrors: []string{"spec.targetPorts"},
		},
		{
			desc: "fails validation when targetPorts exceeds max items",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.TargetPorts = []inferencev1.Port{
					{Number: 8001},
					{Number: 8002},
					{Number: 8003},
					{Number: 8004},
					{Number: 8005},
					{Number: 8006},
					{Number: 8007},
					{Number: 8008},
					{Number: 8009},
				}
			},
			wantErrors: []string{"spec.targetPorts"},
		},
		{
			desc: "fails validation when targetPort number is out of range",
			mutate: func(ip *inferencev1.InferencePool) {
				ip.Spec.TargetPorts = []inferencev1.Port{{Number: 70000}}
			},
			wantErrors: []string{"spec.targetPorts[0].number"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			ip := baseInferencePool.DeepCopy()
			ip.Name = fmt.Sprintf("test-pool-%v", time.Now().UnixNano())

			if tc.mutate != nil {
				tc.mutate(ip)
			}
			err := k8sClient.Create(ctx, ip)

			if (len(tc.wantErrors) != 0) != (err != nil) {
				t.Fatalf("Unexpected response while creating InferencePool; got err=\n%v\n; want error=%v", err, len(tc.wantErrors) != 0)
			}

			var missingErrorStrings []string
			for _, wantError := range tc.wantErrors {
				if !celErrorStringMatches(err.Error(), wantError) {
					missingErrorStrings = append(missingErrorStrings, wantError)
				}
			}
			if len(missingErrorStrings) != 0 {
				t.Errorf("Unexpected response while creating InferencePool; got err=\n%v\n; missing strings within error=%q", err, missingErrorStrings)
			}
		})
	}
}
