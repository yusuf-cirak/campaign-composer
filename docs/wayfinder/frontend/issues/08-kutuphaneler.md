# Kütüphaneler, form ve state

Type: grilling
Status: resolved
Blocked by: 01, 04

## Question

Kesin yığının üstüne hangi kütüphaneler eklenecek, form ve ekran state'i nasıl tutulacak?

- shadcn'in altındaki bileşen tabanı: Base UI veya Radix.
- Form: kütüphane veya React'in kendi olanakları. Elle düzenleme `version` taşır ve 409 alabilir.
- API yanıtlarının tip güvenliği ve doğrulanması.
- Sahte API, grafik, hareket ve test araçlarından hangilerinin gerçekten gerektiği.

## Answer

Kurallar D53'te, elenenler ve ölçümler [ADR 0026](../../../adr/0026-arayuz-kutuphaneleri.md) içindedir.

- **Taban:** shadcn ve Base UI.
- **Form ve state:** React'in kendi state'i; kampanya durumu Query cache'inde (D52).
- **API yanıtları:** Zod şemaları. Uymayan yanıt sayı olarak gösterilmez.
- **Sahte API ve test:** MSW; Vitest gerçek tarayıcıda.
- **affectUI, beUI, OrbUI:** Kurulmaz. "Yazılıyor" göstergesi shadcn'in `shimmer` ve `Marker` parçalarıyla yapılır, affectUI'ın email taslağı görsel referanstır.

Denenmedi: Vitest'in container'daki tarayıcıda MSW ile çalışması. Kalıcı prototipin ilk ticket'ında sınanır.
