// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

/** Approval and rejection of one enrollment request, kept out of the UI components. */
export function useEnrollmentDecision(requestId: string) {
    const form = useForm({ request_id: requestId, code: '' });
    /** Approve with the code typed from the agent's screen. */
    const approve = (event: FormEvent) => {
        event.preventDefault();
        form.post('/relay/enrollments/approve', { preserveScroll: true });
    };
    /** Reject the request; it needs no code. */
    const reject = () =>
        router.post(
            '/relay/enrollments/reject',
            { request_id: requestId },
            { preserveScroll: true, onError: (errors: Record<string, string>) => form.setError(errors) },
        );
    return {
        code: form.data.code,
        setCode: (code: string) => form.setData('code', code),
        error: form.errors.code ?? form.errors.request_id,
        busy: form.processing,
        canApprove: form.data.code.replace(/[\s-]/g, '').length === 8,
        approve,
        reject,
    };
}
