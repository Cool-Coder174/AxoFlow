package introspect

import (
	"testing"
)

func TestGoParserBasicFile(t *testing.T) {
	src := []byte(`package main

import (
	"fmt"
	"net/http"
)

const Version = "1.0"

type Server struct {
	Port int
}

type Handler interface {
	Handle(w http.ResponseWriter, r *http.Request)
}

func main() {
	fmt.Println("hello")
}

func NewServer(port int) *Server {
	return &Server{Port: port}
}

func (s *Server) Start() error {
	return nil
}

func helper() {}
`)
	p := &GoParser{}
	result, err := p.ParseFile("main.go", src)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}

	if result.Package != "main" {
		t.Errorf("expected package main, got %q", result.Package)
	}
	if len(result.Imports) != 2 {
		t.Errorf("expected 2 imports, got %d", len(result.Imports))
	}

	symbolNames := make(map[string]bool)
	for _, s := range result.Symbols {
		symbolNames[s.Name] = true
	}

	for _, expected := range []string{"Version", "Server", "Handler", "main", "NewServer", "Start", "helper"} {
		if !symbolNames[expected] {
			t.Errorf("missing symbol %q", expected)
		}
	}

	exported := 0
	for _, s := range result.Symbols {
		if s.IsExported {
			exported++
		}
	}
	if exported != 5 {
		t.Errorf("expected 5 exported symbols (Version, Server, Handler, NewServer, Start), got %d", exported)
	}

	hasHTTPHint := false
	hasExecHint := false
	for _, h := range result.RoleHints {
		if h == "http" {
			hasHTTPHint = true
		}
		if h == "executable" {
			hasExecHint = true
		}
	}
	if !hasHTTPHint {
		t.Error("expected http role hint from net/http import")
	}
	if !hasExecHint {
		t.Error("expected executable role hint from package main")
	}
}

func TestGoParserTestFile(t *testing.T) {
	p := &GoParser{}
	result, err := p.ParseFile("foo_test.go", []byte(`package foo`))
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}
	hasTestHint := false
	for _, h := range result.RoleHints {
		if h == "test" {
			hasTestHint = true
		}
	}
	if !hasTestHint {
		t.Error("expected test role hint for _test.go file")
	}
}

func TestTypeScriptParser(t *testing.T) {
	src := []byte(`import { useState } from 'react'
import axios from 'axios'
import type { Config } from './config'

export interface UserService {
  getUser(id: string): Promise<User>
}

export class AuthProvider {
  constructor(private config: Config) {}
}

export type UserID = string

export enum Role {
  Admin,
  User,
}

export function createApp() {
  return {}
}

export const VERSION = "1.0"

const internal = "private"
`)
	p := &TypeScriptParser{}
	result, err := p.ParseFile("app.ts", src)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}

	if len(result.Imports) < 2 {
		t.Errorf("expected at least 2 imports, got %d", len(result.Imports))
	}

	symbolNames := make(map[string]string)
	for _, s := range result.Symbols {
		symbolNames[s.Name] = s.Kind
	}

	checks := map[string]string{
		"UserService":  "interface",
		"AuthProvider": "class",
		"UserID":       "type",
		"Role":         "enum",
		"createApp":    "function",
		"VERSION":      "const",
	}
	for name, expectedKind := range checks {
		if kind, ok := symbolNames[name]; !ok {
			t.Errorf("missing symbol %q", name)
		} else if kind != expectedKind {
			t.Errorf("symbol %q: expected kind %q, got %q", name, expectedKind, kind)
		}
	}

	exportedCount := 0
	for _, s := range result.Symbols {
		if s.IsExported {
			exportedCount++
		}
	}
	if exportedCount < 5 {
		t.Errorf("expected at least 5 exported symbols, got %d", exportedCount)
	}
}

func TestRustParser(t *testing.T) {
	src := []byte(`use std::collections::HashMap;
use serde::{Serialize, Deserialize};

pub struct Config {
    name: String,
}

pub enum Status {
    Active,
    Inactive,
}

pub trait Service {
    fn run(&self) -> Result<(), Error>;
}

pub fn create_config() -> Config {
    Config { name: String::new() }
}

fn helper() {}

pub const MAX_RETRIES: u32 = 3;

mod tests;
`)
	p := &RustParser{}
	result, err := p.ParseFile("lib.rs", src)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}

	if len(result.Imports) < 2 {
		t.Errorf("expected at least 2 imports, got %d", len(result.Imports))
	}

	symbolNames := make(map[string]string)
	for _, s := range result.Symbols {
		symbolNames[s.Name] = s.Kind
	}

	for _, name := range []string{"Config", "Status", "Service", "create_config", "helper", "MAX_RETRIES"} {
		if _, ok := symbolNames[name]; !ok {
			t.Errorf("missing symbol %q", name)
		}
	}

	exported := 0
	for _, s := range result.Symbols {
		if s.IsExported {
			exported++
		}
	}
	if exported < 4 {
		t.Errorf("expected at least 4 exported symbols, got %d", exported)
	}

	hasSerdeHint := false
	for _, h := range result.RoleHints {
		if h == "serialization" {
			hasSerdeHint = true
		}
	}
	if !hasSerdeHint {
		t.Error("expected serialization role hint from serde import")
	}
}

func TestPythonParser(t *testing.T) {
	src := []byte(`import os
from pathlib import Path
from fastapi import FastAPI

MAX_RETRIES = 10
API_VERSION = "v2"

class UserRepository:
    def __init__(self, db):
        self.db = db

    def find_user(self, user_id):
        pass

    def _internal(self):
        pass

def create_app():
    return FastAPI()

async def fetch_data(url):
    pass

def _private_helper():
    pass
`)
	p := &PythonParser{}
	result, err := p.ParseFile("app.py", src)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}

	if len(result.Imports) < 3 {
		t.Errorf("expected at least 3 imports, got %d", len(result.Imports))
	}

	symbolNames := make(map[string]bool)
	for _, s := range result.Symbols {
		symbolNames[s.Name] = true
	}

	for _, expected := range []string{"MAX_RETRIES", "API_VERSION", "UserRepository", "create_app", "fetch_data"} {
		if !symbolNames[expected] {
			t.Errorf("missing symbol %q", expected)
		}
	}

	hasWebHint := false
	for _, h := range result.RoleHints {
		if h == "web-framework" {
			hasWebHint = true
		}
	}
	if !hasWebHint {
		t.Error("expected web-framework role hint from fastapi import")
	}
}

func TestDartParser(t *testing.T) {
	src := []byte(`import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

abstract class BaseWidget {
  Widget build(BuildContext context);
}

class HomeScreen extends StatelessWidget {
  Widget build(BuildContext context) {
    return Container();
  }
}

enum AppTheme {
  light,
  dark,
}

typedef WidgetCallback = void Function(Widget);

void main() {
  runApp(MyApp());
}
`)
	p := &DartParser{}
	result, err := p.ParseFile("main.dart", src)
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}

	if len(result.Imports) < 2 {
		t.Errorf("expected at least 2 imports, got %d", len(result.Imports))
	}

	symbolNames := make(map[string]string)
	for _, s := range result.Symbols {
		symbolNames[s.Name] = s.Kind
	}

	if _, ok := symbolNames["BaseWidget"]; !ok {
		t.Error("missing class BaseWidget")
	}
	if _, ok := symbolNames["HomeScreen"]; !ok {
		t.Error("missing class HomeScreen")
	}
	if _, ok := symbolNames["AppTheme"]; !ok {
		t.Error("missing enum AppTheme")
	}

	hasFlutter := false
	for _, h := range result.RoleHints {
		if h == "flutter" {
			hasFlutter = true
		}
	}
	if !hasFlutter {
		t.Error("expected flutter role hint")
	}
}

func TestTopSymbolNames(t *testing.T) {
	symbols := []SymbolInfo{
		{Name: "FooStruct", Kind: "struct", IsExported: true},
		{Name: "BarInterface", Kind: "interface", IsExported: true},
		{Name: "DoSomething", Kind: "function", IsExported: true},
		{Name: "helper", Kind: "function", IsExported: false},
	}

	names := topSymbolNames(symbols, 10)
	if len(names) != 4 {
		t.Errorf("expected 4 names (all from input), got %d: %v", len(names), names)
	}
	if names[0] != "FooStruct" {
		t.Errorf("expected FooStruct first (struct priority), got %q", names[0])
	}
	if names[1] != "BarInterface" {
		t.Errorf("expected BarInterface second (interface priority), got %q", names[1])
	}
}

func TestInferRoleFromHints(t *testing.T) {
	tests := []struct {
		hints    []string
		expected string
	}{
		{[]string{"executable", "cli"}, "CLI application"},
		{[]string{"http", "database"}, "API service"},
		{[]string{"tui"}, "TUI application"},
		{[]string{"react"}, "frontend application"},
		{[]string{}, ""},
	}
	for _, tt := range tests {
		got := inferRoleFromHints(tt.hints)
		if got != tt.expected {
			t.Errorf("inferRoleFromHints(%v) = %q, want %q", tt.hints, got, tt.expected)
		}
	}
}
