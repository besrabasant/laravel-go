package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&RelayAgentCreate{},
	&RelayAgentIssueToken{},
	&RelayAgentRevokeToken{},
	&RelayMessagePurge{},
	&RelayAgentEnroll{},
	&RelayEnrollmentList{},
	&RelayEnrollmentApprove{},
	&RelayEnrollmentReject{},
	&RelayEnrollmentPrune{},
}
