export default defineAppConfig({
  ui: {
    colors: { primary: 'moss', neutral: 'stone' },
    button: { slots: { base: 'font-semibold rounded-full cursor-pointer' } },
    input: { slots: { base: 'rounded-lg bg-white ring-stone-200 focus:ring-moss-500' } },
    select: { slots: { base: 'rounded-lg bg-white ring-stone-200 focus:ring-moss-500' } },
    textarea: { slots: { base: 'rounded-lg bg-white ring-stone-200 focus:ring-moss-500' } }
  }
})
