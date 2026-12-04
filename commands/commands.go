package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&RelayAgentCreate{},
	&RelayAgentIssueToken{},
	&RelayAgentTokens{},
	&RelayAgentRevokeToken{},
	&RelayMessagePurge{},
	&RelayAgentEnroll{},
	&RelayAgentCryptoRefresh{},
	&RelayAgentProxy{},
	&RelayEnrollmentList{},
	&RelayEnrollmentApprove{},
	&RelayEnrollmentReject{},
	&RelayEnrollmentPrune{},
	&RelayKeyPackagePrune{},
}
