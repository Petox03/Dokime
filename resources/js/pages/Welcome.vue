<script setup lang="ts">
import laravel from '../../images/laravel.svg';

interface Props {
    laravelVersion: string;
}

defineProps<Props>();

const docs = 'https://laravel.com/go/docs';
</script>

<template>
    <main class="flex min-h-screen items-center justify-center bg-white px-6 text-[#1b1b18]">
        <section class="flex flex-col items-center gap-5 text-center">
            <img :src="laravel" alt="Laravel" :title="`Laravel for Go v${laravelVersion}`" class="h-8 w-auto" />
            <div>
                <h1 class="text-3xl font-semibold">Dokime</h1>
                <p class="mt-2 text-sm text-[#706f6c]">Laravel Go + Inertia + Vue listo para desarrollo local.</p>
            </div>
            <a
                :href="docs"
                target="_blank"
                class="text-xs font-medium text-zinc-500 underline decoration-zinc-500/30 underline-offset-4 transition hover:decoration-zinc-500"
            >
                Documentación de Laravel Go
            </a>
        </section>
    </main>
</template>
