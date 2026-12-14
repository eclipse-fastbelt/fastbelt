// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

// Package plugintest helps testing Fastbelt plugins.
//
// The artifacts of the plugin API are read-only interfaces that plugins
// cannot construct. [Build] produces real artifacts instead: it runs a
// complete build of inline grammar text in temporary directories and returns
// what a plugin would receive.
//
//	func TestMyPlugin(t *testing.T) {
//		artifacts := plugintest.Build(t, map[string]string{
//			"greetings.fb": `
//				grammar Greetings
//				interface Greeting { Name string }
//				entry Greeting: "hello" Name=ID
//				token ID: /[a-z]+/
//				hidden token WS: /\s+/
//			`,
//		})
//		plugin := &MyPlugin{OutFile: "keywords.txt"}
//		if err := plugin.Build(artifacts); err != nil {
//			t.Fatal(err)
//		}
//		// Check the output, which MyPlugin wrote relative to
//		// artifacts.OutputDir().
//	}
package plugintest
