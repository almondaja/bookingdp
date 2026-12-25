/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,jsx}'],
  theme: {
    extend: {
      // Warna & branding bisa diganti lewat /api/settings (CSS variable)
      colors: {
        brand: 'var(--brand, #16a34a)',
      },
    },
  },
  plugins: [],
}
