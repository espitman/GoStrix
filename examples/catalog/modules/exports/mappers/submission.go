package mappers

import (
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/dto/request"
	"github.com/espitman/GoStrix/examples/catalog/modules/exports/types"
)

func Submission(v request.Create, account, tenant, key, attempt string) types.Submission {
	return types.Submission{Account: account, Tenant: tenant, Intent: key, Document: v.Document, Attempt: attempt}
}
