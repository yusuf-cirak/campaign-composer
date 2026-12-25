# Modular monolith kullanılmaz

Kod önce dört modüllü bir modular monolith olarak planlandı. Uygulama büyük olmadığı için vazgeçildi; tek projede sade servis katmanları kullanılır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D38.

## Elenen seçenekler

- Modular monolith (ilk karar): her modüle ayrı şema, ayrı migration, `contracts` paketi ve sınır testi gerekir. `delivery` alıcıları doğrudan sorgulayamaz, `audience` üzerinden sayfa sayfa alır. Bu ölçekte bedeli faydasından büyüktür.
- Mikroservisler: ağ hataları ve dağıtık işlemler getirir, bu ölçekte faydası yoktur.

## Bedeli

Parçaların birbirine bağlanmasını artık derleyici engellemez. Bir parçayı sonradan ayrı servise çıkarmak daha çok iş ister.
