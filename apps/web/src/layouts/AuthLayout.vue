<template>
  <main class="mx-auto flex min-h-dvh w-full max-w-sm flex-col justify-center gap-8 px-5 py-10">
    <header class="flex items-center gap-3">
      <img src="/favicon.svg" alt="" class="size-10" />
      <div>
        <p class="text-xl font-bold">NotaX</p>
        <p class="text-sm text-muted">Suas notas. Sua organização. Seu controle.</p>
      </div>
    </header>
    <RouterView />
  </main>
</template>
