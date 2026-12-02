// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

// Package modeltest holds helpers that make model entities for tests.
package modeltest

import "m4o.io/pbf/v2/model"

// WithInfo sets the Info of e and returns e.
func WithInfo[E interface{ SetInfo(info model.Info) }](e E, info model.Info) E {
	e.SetInfo(info)

	return e
}
