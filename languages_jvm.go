// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"path/filepath"
	"slices"
	"strings"

	gradleparser "github.com/eshu-hq/eshu-parser/gradle"
	gradlecatalog "github.com/eshu-hq/eshu-parser/gradle/catalog"
	gradlewrapper "github.com/eshu-hq/eshu-parser/gradle/wrapper"
	groovyparser "github.com/eshu-hq/eshu-parser/groovy"
	javaparser "github.com/eshu-hq/eshu-parser/java"
	kotlinparser "github.com/eshu-hq/eshu-parser/kotlin"
	mavenparser "github.com/eshu-hq/eshu-parser/maven"
	sbtparser "github.com/eshu-hq/eshu-parser/sbt"
	scalaparser "github.com/eshu-hq/eshu-parser/scala"
)

// parseGradle returns the Gradle parser payload for one repository file. A
// build script (build.gradle Groovy DSL or build.gradle.kts Kotlin DSL) goes
// to the build-script parser; a version catalog (libs.versions.toml) goes to
// the catalog parser. Gradle execution and source-set resolution stay out of
// both; unresolved version interpolations surface as partial/unresolved
// evidence so the supply-chain reducer never sees fabricated versions.
func (e *Engine) parseGradle(path string, isDependency bool, options Options) (map[string]any, error) {
	if strings.EqualFold(filepath.Base(path), "libs.versions.toml") {
		return gradlecatalog.Parse(path, isDependency, sharedOptions(options))
	}
	return gradleparser.Parse(path, isDependency, sharedOptions(options))
}

// parseGradleWrapper adapts the wrapper package into the engine contract. The
// package emits the Gradle version and the distribution type only, and it
// ignores IndexSource, so the engine never echoes a gradle-wrapper.properties
// body into parser output. It has its own entry point, not a branch of
// parseGradle, because the file is bound to the metadata content-store policy
// and must never reach the build-script parser, which echoes the body.
func (e *Engine) parseGradleWrapper(path string, isDependency bool, options Options) (map[string]any, error) {
	return gradlewrapper.Parse(path, isDependency, sharedOptions(options))
}

// parseSbt returns the sbt build definition parser payload for one build.sbt.
// It lives beside the Gradle wrapper because both are JVM build manifests that
// emit the same dependency row contract. sbt is a Scala DSL, so the parser
// reads literal string forms only and reports non-literal declarations as
// bounded counts instead of evaluating Scala or resolving settings across
// files. repoRoot decides the meta-build flag from the path relative to the
// repository.
func (e *Engine) parseSbt(repoRoot, path string, isDependency bool, options Options) (map[string]any, error) {
	return sbtparser.Parse(repoRoot, path, isDependency, sharedOptions(options))
}

// parseJVMBuild routes the JVM build manifests that share one dependency row
// contract: sbt definitions go to the sbt scanner, the gradle_wrapper
// definition to the wrapper reader, and every other admitted file to the Gradle
// parser. The wrapper is chosen by definition language, never by file name, so
// no name can reach the build-script parser through it.
func (e *Engine) parseJVMBuild(language, repoRoot, path string, isDependency bool, options Options) (map[string]any, error) {
	switch language {
	case "sbt_properties":
		return sbtparser.ParseBuildProperties(path, isDependency)
	case "sbt":
		return e.parseSbt(repoRoot, path, isDependency, options)
	case "gradle_wrapper":
		return e.parseGradleWrapper(path, isDependency, options)
	}
	return e.parseGradle(path, isDependency, options)
}

func (e *Engine) parseGroovy(path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("groovy")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("groovy", parser)

	return groovyparser.ParseWithParser(path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanGroovy(path string) ([]string, error) {
	parser, err := e.runtime.Parser("groovy")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("groovy", parser)

	return groovyparser.PreScanWithParser(path, parser)
}

// ExtractGroovyPipelineMetadata returns the explicit Jenkins/Groovy signals
// that the parser can safely prove from source text.
func ExtractGroovyPipelineMetadata(sourceText string) map[string]any {
	return extractGroovyPipelineMetadata(sourceText)
}

func extractGroovyPipelineMetadata(sourceText string) map[string]any {
	return groovyparser.PipelineMetadata(sourceText).Map()
}

func (e *Engine) parseJava(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("java")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("java", parser)

	return javaparser.Parse(path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanJava(path string) ([]string, error) {
	parser, err := e.runtime.Parser("java")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("java", parser)

	names, err := javaparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parseKotlin(repoRoot string, path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("kotlin")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("kotlin", parser)

	return kotlinparser.Parse(repoRoot, path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanKotlin(repoRoot string, path string) ([]string, error) {
	parser, err := e.runtime.Parser("kotlin")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("kotlin", parser)

	return kotlinparser.PreScan(repoRoot, path, parser)
}

// parseMaven returns the Maven (pom.xml) parser payload for one repository
// manifest. Maven build execution and parent POM resolution stay out of the
// parser; unresolved property references surface as partial/unresolved
// evidence so the supply-chain reducer never sees fabricated versions.
func (e *Engine) parseMaven(path string, isDependency bool, options Options) (map[string]any, error) {
	return mavenparser.Parse(path, isDependency, sharedOptions(options))
}

func (e *Engine) parseScala(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("scala")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("scala", parser)

	return scalaparser.Parse(path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanScala(path string) ([]string, error) {
	parser, err := e.runtime.Parser("scala")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("scala", parser)

	names, err := scalaparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}
