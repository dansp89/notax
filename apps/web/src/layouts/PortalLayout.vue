<template>
  <div class="min-h-dvh">
    <header class="border-b border-line bg-surface">
      <div class="mx-auto flex w-full max-w-3xl items-center gap-2.5 px-4 py-4 md:px-8">
        <img src="/favicon.svg" alt="" class="size-8" />
        <span class="text-lg font-bold">NotaX</span>
        <span class="text-sm text-muted">Portal do contador</span>
      </div>
    </header>
    <main class="mx-auto w-full max-w-3xl px-4 pt-6 pb-16 md:px-8 md:py-10">
      <RouterView />
    </main>
  </div>
</template>
