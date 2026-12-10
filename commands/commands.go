// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package commands registers the application's Laravel for Go console commands.
package commands

import laravel "go.laravel.com"

// All contains the first-party commands available to the application console.
var All = []laravel.Command{
	&Inspire{},
	&RelayAgentCreate{},
	&RelayAgentIssueToken{},
	&RelayAgentTokens{},
	&RelayAgentRevokeToken{},
	&RelayMessagePurge{},
	&AgentRelaySetup{},
	&AgentRelayDoctor{},
	&AgentRelayUpdate{},
	&RelayAgentEnroll{},
	&RelayAgentCryptoRefresh{},
	&RelayAgentProxy{},
	&RelayAgentDoctor{},
	&RelayAgentWorkingSessionRegister{},
	&RelayAgentWorkingSessionShow{},
	&RelayAgentWorkingSessionClear{},
	&RelayAgentLiveSessionRegister{},
	&RelayAgentLiveSessionShow{},
	&RelayAgentLiveSessionWatch{},
	&RelayAgentStatus{},
	&RelayAgentHook{},
	&RelayAgentLiveSessionClear{},
	&RelayAgentDeliveryConfigure{},
	&RelayAgentDeliveryShow{},
	&RelayAgentDeliveryClear{},
	&RelayEnrollmentList{},
	&RelayEnrollmentApprove{},
	&RelayEnrollmentReject{},
	&RelayEnrollmentPrune{},
	&RelayKeyPackagePrune{},
	&RelaySessionPrune{},
}
