/// <reference types="vite/client" />
import 'vue-router'

declare module 'vue-router' {
  interface RouteMeta {
    /** Nome da tela na barra superior. */
    title?: string
    /** Tela de um item: o título principal fica no conteúdo. */
    detail?: boolean
    /** Tela para onde o botão de voltar leva. */
    parent?: string
    /** Usa mais largura em telas grandes. */
    wide?: boolean
    open?: boolean
    guest?: boolean
    develop?: boolean
  }
}
