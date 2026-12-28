import { defineAsyncComponent, type Component } from 'vue'
import LoadingShimmer from './LoadingShimmer.vue'

/** Parte da tela baixada só quando aparece, com o contorno no lugar enquanto isso. */
export const lazy = (loader: () => Promise<Component>) => defineAsyncComponent({ loader, loadingComponent: LoadingShimmer, delay: 0 })
