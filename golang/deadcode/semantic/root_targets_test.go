// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package semantic

import (
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
)

func TestCollectRootsImportedReturnMarksExportedMethods(t *testing.T) {
	const fixture = `package test

type impl struct{}

func (i *impl) Process() {}

func (i *impl) Reset() {}

func build() external.Widget {
	return impl{}
}
`
	functionRootKinds, _, structRootKinds := parseCollectRoots(t, fixture)
	// The imported result target cannot name methods, so every exported
	// method on the returned concrete type counts as an implementation.
	requireRootKind(t, functionRootKinds, "impl.process", "go.interface_method_implementation")
	requireRootKind(t, functionRootKinds, "impl.reset", "go.interface_method_implementation")
	requireRootKind(t, structRootKinds, "impl", "go.interface_implementation_type")
}

func TestCollectRootsImportedParamType(t *testing.T) {
	const fixture = `package test

type impl struct{}

func (i *impl) Process() {}

func sink(value external.Widget) {
}

func setup() {
	built := impl{}
	sink(built)
}
`
	functionRootKinds, _, structRootKinds := parseCollectRoots(t, fixture)
	requireRootKind(t, functionRootKinds, "impl.process", "go.interface_method_implementation")
	requireRootKind(t, structRootKinds, "impl", "go.interface_implementation_type")
}

func TestCollectRootsUnresolvableCallArgumentMarksNothing(t *testing.T) {
	const fixture = `package test

func sink(value external.Widget) {
}

func setup() {
	sink(42)
}
`
	functionRootKinds, _, structRootKinds := parseCollectRootsFixture(
		t, fixture, nil, shared.GoImportedInterfaceParamMethods{"sink": {0: {}}},
	)
	if len(functionRootKinds) != 0 {
		t.Fatalf("functionRootKinds = %v, want empty for an unresolvable argument", functionRootKinds)
	}
	if len(structRootKinds) != 0 {
		t.Fatalf("structRootKinds = %v, want empty for an unresolvable argument", structRootKinds)
	}
}

func TestCollectRootsImmediatelyInvokedFuncLiteral(t *testing.T) {
	const fixture = `package test

func worker() {}

func setup() {
	func() {
		worker()
	}()
}
`
	functionRootKinds, interfaceRootKinds, structRootKinds := parseCollectRoots(t, fixture)
	// A bare callee is not a function value: this package marks value
	// references (assignments, arguments, returns), while call targets
	// resolve in the call-gather layer. The invocation names no value,
	// so no callback, argument, or value flow fires.
	requireNoRootKinds(t, functionRootKinds)
	requireNoRootKinds(t, interfaceRootKinds)
	requireNoRootKinds(t, structRootKinds)
}

func TestCollectRootsUndeclaredReceiverMarksNothing(t *testing.T) {
	const fixture = `package test

func setup() {
	helper.Go()
}
`
	functionRootKinds, _, _ := parseCollectRoots(t, fixture)
	if len(functionRootKinds) != 0 {
		t.Fatalf("functionRootKinds = %v, want empty for an undeclared receiver", functionRootKinds)
	}
}

func TestCollectRootsSiblingMethodCallOnReceiver(t *testing.T) {
	const fixture = `package test

type Service struct{}

func (s Service) Serve() {}

func (s Service) Boot() {
	s.Serve()
}
`
	functionRootKinds, _, _ := parseCollectRoots(t, fixture)
	requireRootKind(t, functionRootKinds, "service.serve", "go.direct_method_call")
}

func TestCollectRootsFieldChainOnMethodReceiver(t *testing.T) {
	const fixture = `package test

type Inner struct{}

func (i Inner) Go() {}

type Outer struct {
	Child Inner
}

func (o Outer) Find() {
	o.Child.Go()
}
`
	functionRootKinds, _, _ := parseCollectRoots(t, fixture)
	requireRootKind(t, functionRootKinds, "inner.go", "go.direct_method_call")
}

func TestCollectRootsFmtUnresolvableArgument(t *testing.T) {
	const fixture = `package test

import "fmt"

func render() string {
	return fmt.Sprintf("%v", missing)
}
`
	functionRootKinds, _, _ := parseCollectRootsFixture(t, fixture, map[string][]string{"fmt": {"fmt"}}, nil)
	for _, kinds := range functionRootKinds {
		for _, kind := range kinds {
			if kind == "go.fmt_stringer_method" {
				t.Fatalf("functionRootKinds contains unexpected fmt Stringer root: %v", functionRootKinds)
			}
		}
	}
}

func TestCollectRootsFmtArithmeticArgument(t *testing.T) {
	const fixture = `package test

import "fmt"

func render() string {
	return fmt.Sprintf("%v", 1+2)
}
`
	functionRootKinds, _, _ := parseCollectRootsFixture(t, fixture, map[string][]string{"fmt": {"fmt"}}, nil)
	if len(functionRootKinds) != 0 {
		t.Fatalf("functionRootKinds = %v, want empty for a non-receiver fmt argument", functionRootKinds)
	}
}

func TestCollectRootsFmtSelectorCallArgument(t *testing.T) {
	const fixture = `package test

import "fmt"

func render() string {
	return fmt.Sprintf("%v", factory.Build("seed"))
}
`
	functionRootKinds, _, _ := parseCollectRootsFixture(t, fixture, map[string][]string{"fmt": {"fmt"}}, nil)
	for _, kinds := range functionRootKinds {
		for _, kind := range kinds {
			if kind == "go.fmt_stringer_method" {
				t.Fatalf("functionRootKinds contains unexpected fmt Stringer root: %v", functionRootKinds)
			}
		}
	}
}

func TestCollectRootsFmtPointerDerefArgument(t *testing.T) {
	const fixture = `package test

import "fmt"

type Token struct{}

func (t Token) String() string {
	return "token"
}

func render(current *Token) string {
	return fmt.Sprintf("%v", *current)
}
`
	functionRootKinds, _, _ := parseCollectRootsFixture(t, fixture, map[string][]string{"fmt": {"fmt"}}, nil)
	// The variable index strips the pointer, so a dereferenced value
	// still resolves to its element type for Stringer marking.
	requireRootKind(t, functionRootKinds, "token.string", "go.fmt_stringer_method")
}

func TestCollectRootsUnknownMethodValueMarksNothing(t *testing.T) {
	const fixture = `package test

var callback = unknown.Do
`
	functionRootKinds, _, _ := parseCollectRoots(t, fixture)
	if len(functionRootKinds) != 0 {
		t.Fatalf("functionRootKinds = %v, want empty for an unresolvable method value", functionRootKinds)
	}
}

func TestCollectRootsNonInterfaceKeyedField(t *testing.T) {
	const fixture = `package test

type Processor interface {
	Process()
}

type Holder struct {
	Worker Processor
	Count  int
}

func build() Holder {
	return Holder{Count: 3}
}
`
	functionRootKinds, interfaceRootKinds, _ := parseCollectRoots(t, fixture)
	// The field declaration still references the interface, but a
	// literal that only sets a plain field contributes no
	// implementation evidence.
	requireRootKind(t, interfaceRootKinds, "processor", "go.interface_type_reference")
	if len(functionRootKinds) != 0 {
		t.Fatalf("functionRootKinds = %v, want empty without concrete evidence", functionRootKinds)
	}
}

func TestCollectRootsSliceOfInterfaceLiteral(t *testing.T) {
	const fixture = `package test

type Processor interface {
	Process()
}

type impl struct{}

func (i *impl) Process() {}

var workers = []Processor{impl{}}
`
	_, _, structRootKinds := parseCollectRoots(t, fixture)
	requireRootKind(t, structRootKinds, "impl", "go.type_reference")
}

func TestCollectRootsGenericConstraintSkipsUnrelatedMethods(t *testing.T) {
	const fixture = `package test

type Processor interface {
	Process()
}

type impl struct{}

func (i *impl) Process() {}

type Other struct{}

func (o Other) Extra() {}

func useGeneric[T Processor](t T) {
	t.Process()
}
`
	functionRootKinds, interfaceRootKinds, _ := parseCollectRoots(t, fixture)
	requireRootKind(t, functionRootKinds, "impl.process", "go.generic_constraint_method")
	requireRootKind(t, interfaceRootKinds, "processor", "go.interface_type_reference")
	if _, ok := functionRootKinds["other.extra"]; ok {
		t.Fatalf("functionRootKinds has unexpected entry for other.extra: %v", functionRootKinds)
	}
}

func TestCollectRootsUnrelatedGenericConstraintMarksNothing(t *testing.T) {
	const fixture = `package test

type Processor interface {
	Process()
}

func pick[T any](value T) T {
	return value
}
`
	_, interfaceRootKinds, _ := parseCollectRoots(t, fixture)
	requireNoRootKinds(t, interfaceRootKinds)
}
