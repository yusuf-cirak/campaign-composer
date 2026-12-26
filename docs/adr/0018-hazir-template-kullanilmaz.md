# Arayüz hazır bir template üzerine kurulmaz

Kampanya uygulamasına uygun, ücretsiz ve Vite ile çalışan bir shadcn template bulunamadı. Bulunanlar genel admin panelleridir; kodun çoğu silinir, seçmediğimiz kütüphaneler devralınırdı.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D47.

## Elenen seçenekler

- [shadcn-admin](https://github.com/satnaing/shadcn-admin): Vite, TanStack Router ve Query kullanır. Ancak README'si başlangıç projesi olmadığını söyler; axios, zustand, recharts ve RTL için değiştirilmiş bileşenler getirir. Kod düzeni için referanstır.
- [Studio Admin, TanStack sürümü](https://github.com/arhamkhnz/tanstack-shadcn-admin-dashboard): TanStack Start kullanır, Query içermez. Bizim `web` servisimiz nginx'in sunduğu statik dosyadır.
- [Chronicle](https://github.com/shadcnstore/shadcn-dashboard-landing-template): Next.js'tir, Vite'a taşınması gerekir. Görsel kalite için referanstır.
- [7ovr starter](https://github.com/7ovr/shadcn-vite-starter): Yığını uyar, ama 5 yıldızı vardır ve neredeyse hiç kullanılmamıştır.
- [useSend](https://github.com/usesend/useSend): Alana yakındır, ama AGPL lisanslı ve Next.js'tir.
- [Email Marketing Kit](https://thefrontkit.com/apps/email-marketing-kit): Alana en yakın üründür, ama ücretlidir ve Next.js'tir.

Adaylar 26 Aralık 2026'da bağımlılıkları, README'leri ve ekran görüntüleriyle değerlendirildi; çalıştırılmadı.
