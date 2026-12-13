// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authorization

import (
	"net"
)

const errAmbiguous = "ambiguous"

var (
	AnonymousUser = Subject{
		Username: "",
		Groups:   []string{},
		IP:       net.ParseIP("127.0.0.1"),
	}

	OAuth2UserClientAClient = Subject{
		ClientID: "a_client",
		IP:       net.ParseIP("127.0.0.1"),
	}

	OAuth2UserClientBClient = Subject{
		ClientID: "b_client",
		IP:       net.ParseIP("127.0.0.1"),
	}

	UserWithGroups = Subject{
		Username: "john",
		Groups:   []string{"dev", "admins"},
		IP:       net.ParseIP("10.0.0.8"),
	}

	John = UserWithGroups

	UserWithoutGroups = Subject{
		Username: "bob",
		Groups:   []string{},
		IP:       net.ParseIP("10.0.0.7"),
	}

	Bob = UserWithoutGroups

	UserWithIPv6Address = Subject{
		Username: "sam",
		Groups:   []string{},
		IP:       net.ParseIP("fec0::1"),
	}

	Sam = UserWithIPv6Address

	UserWithIPv6AddressAndGroups = Subject{
		Username: "sam",
		Groups:   []string{"dev", "admins"},
		IP:       net.ParseIP("fec0::2"),
	}

	Sally = UserWithIPv6AddressAndGroups
)
