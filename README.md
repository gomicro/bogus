# Bogus

[![Build](https://github.com/gomicro/bogus/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/gomicro/bogus/actions/workflows/build.yml?query=branch%3Amain)
[![Go Reference](https://pkg.go.dev/badge/github.com/gomicro/bogus.svg)](https://pkg.go.dev/github.com/gomicro/bogus)
[![Release](https://img.shields.io/github/v/release/gomicro/bogus)](https://github.com/gomicro/bogus/releases/latest)
[![License](https://img.shields.io/github/license/gomicro/bogus)](LICENSE.md)

Bogus helps Go tests simulate HTTP services and inspect the requests they receive.

## Primary Use Case

Tests that depend on an HTTP service can configure local endpoints with different
responses, then inspect recorded requests and hit counts without relying on the
real service.

## API Reference

See the [Go reference](https://pkg.go.dev/github.com/gomicro/bogus) for the API.
