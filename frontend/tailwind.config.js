/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,jsx}'],
  theme: {
    extend: {
      // Warna & branding bisa diganti lewat /api/settings (CSS variable --brand)
      colors: {
        brand: 'var(--brand, #12b76a)',
        court: {
          900: '#0B3D2E', // lantai karet lapangan
          800: '#10493A',
          700: '#175644',
        },
        chalk: '#FAFAF5',
        amber: { board: '#FFB020' },
        coral: '#E4572E',
        ink: '#12140F',
      },
      fontFamily: {
        display: ['Anton', 'Impact', 'sans-serif'],
        body: ['"Space Grotesk"', 'system-ui', 'sans-serif'],
      },
      boxShadow: {
        // bayangan keras ala stiker/tiket, bukan soft shadow SaaS
        hard: '4px 4px 0 0 #12140F',
        'hard-sm': '3px 3px 0 0 #12140F',
        'hard-brand': '4px 4px 0 0 var(--brand, #12b76a)',
      },
    },
  },
  plugins: [],
}
