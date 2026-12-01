// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package mobile

const (
	// ApprovalCheckNone is the approval check level of the device presence key, which approves with a tap.
	ApprovalCheckNone = "none"

	// ApprovalCheckReauthentication is the approval check level of the device reauthentication key, which approves
	// with biometrics or the device passcode.
	ApprovalCheckReauthentication = "reauthentication"

	// ApprovalCheckBiometrics is the approval check level of the device key, which approves with a strong biometric.
	ApprovalCheckBiometrics = "biometrics"
)

// ApprovalChecks returns every approval check level, weakest first.
func ApprovalChecks() []string {
	return []string{ApprovalCheckNone, ApprovalCheckReauthentication, ApprovalCheckBiometrics}
}

// IsApprovalCheck returns true if the value is a known approval check level.
func IsApprovalCheck(level string) bool {
	return approvalCheckRank(level) >= 0
}

// MeetsApprovalCheck returns true if the level is known and at or above the minimum.
func MeetsApprovalCheck(level, minimum string) bool {
	rank := approvalCheckRank(level)

	return rank >= 0 && rank >= approvalCheckRank(minimum)
}

// MinimumApprovalCheck returns the weakest approval check level Authelia accepts for the given enforcement options.
func MinimumApprovalCheck(enforceReauthentication, enforceBiometrics bool) string {
	switch {
	case enforceBiometrics:
		return ApprovalCheckBiometrics
	case enforceReauthentication:
		return ApprovalCheckReauthentication
	default:
		return ApprovalCheckNone
	}
}

func approvalCheckRank(level string) int {
	switch level {
	case ApprovalCheckNone:
		return 0
	case ApprovalCheckReauthentication:
		return 1
	case ApprovalCheckBiometrics:
		return 2
	default:
		return -1
	}
}
