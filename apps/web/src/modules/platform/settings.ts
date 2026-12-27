export const labels: Record<string, string> = {
  'auth.registration_enabled': 'Mostrar "Criar conta" na tela de entrada',
  'auth.password_reset_enabled': 'Mostrar "Esqueci a senha" na tela de entrada',
  'auth.session_idle_minutes': 'Sessão sem uso (minutos)',
  'auth.session_max_minutes': 'Duração máxima da sessão (minutos)',
  'auth.invite_days': 'Validade dos convites e do primeiro acesso (dias)',
  'auth.password_reset_minutes': 'Validade do link de senha (minutos)',
  'auth.email_verification_minutes': 'Validade da confirmação de e-mail (minutos)',
  'nfce.sefaz_lookup': 'Buscar na SEFAZ os dados das notas capturadas por QR Code',
  'nfe.distribution': 'Permitir a busca automática de NF-e com certificado digital',
  'retention.finished_jobs_days': 'Guardar tarefas concluídas (dias)',
  'retention.idempotency_hours': 'Guardar chaves de repetição (horas)',
  'retention.security_events_days': 'Guardar eventos de segurança (dias)',
  'retention.share_access_logs_days': 'Guardar acessos de contadores (dias)',
  'share.link_days': 'Validade padrão do link do contador (dias)',
  'share.link_max_days': 'Validade máxima do link do contador (dias)',
  'share.max_accesses': 'Acessos padrão por link',
  'share.max_failed_codes': 'Códigos errados até bloquear o link',
  'share.otp_attempts': 'Tentativas por código',
  'share.otp_minutes': 'Validade do código (minutos)',
  'share.otp_resend_seconds': 'Espera para reenviar o código (segundos)',
  'share.session_idle_minutes': 'Sessão do contador sem uso (minutos)',
  'share.session_max_minutes': 'Duração máxima da sessão do contador (minutos)',
}
export const hints: Record<string, string> = {
  'nfe.distribution': 'Desligado, nenhum workspace busca notas. Cada um tem a própria configuração.',
  'auth.registration_enabled': 'Desligado, só entra quem você cadastrar ou convidar.',
  'auth.password_reset_enabled': 'Desligado, só você envia links de acesso, em Usuários. Se esquecer a sua própria senha, não haverá como recuperá-la por aqui.',
}

/** Cada configuração aparece em uma única subaba. */
export const groups = {
  entry: ['auth.registration_enabled', 'auth.password_reset_enabled'],
  sessions: ['auth.session_idle_minutes', 'auth.session_max_minutes'],
  links: ['auth.invite_days', 'auth.password_reset_minutes', 'auth.email_verification_minutes'],
  capture: ['nfce.sefaz_lookup'],
  distribution: ['nfe.distribution'],
  shareLinks: ['share.link_days', 'share.link_max_days', 'share.max_accesses'],
  shareCodes: ['share.otp_minutes', 'share.otp_attempts', 'share.otp_resend_seconds', 'share.max_failed_codes'],
  shareSessions: ['share.session_idle_minutes', 'share.session_max_minutes'],
  retention: ['retention.security_events_days', 'retention.share_access_logs_days', 'retention.finished_jobs_days', 'retention.idempotency_hours'],
} as const
