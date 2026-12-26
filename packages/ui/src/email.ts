/** Máscara: e-mail não tem espaços nem diferencia maiúsculas. */
export const maskEmail = (text: string) => text.replace(/\s/g, '').toLowerCase()

/** Mesma regra básica da API: um "@" e um domínio completo, como exemplo.com. */
export const validEmail = (text: string) => text.length <= 254 && /^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$/.test(text)
