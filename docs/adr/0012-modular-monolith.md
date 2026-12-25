# Kod modular monolith olarak düzenlenir

Dört modül tek kod tabanında çalışır. Sınırları Go derleyicisi ve test korur.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D38.

## Elenen seçenekler

- Mikroservisler: ağ hataları ve dağıtık işlemler getirir, bu ölçekte faydası yoktur.
- Modülsüz tek proje: tablolar ve kurallar zamanla birbirine bağlanır.
- Her modüle ayrı çalıştırılabilir host: ayırma ihtiyacı doğana kadar gereksizdir. `api` ve `worker` bütün modülleri birleştirir.

## Bedeli

`delivery` müşteri tablosuna doğrudan bakamaz. Alıcıları `audience` üzerinden sayfa sayfa alır; tek bir `INSERT ... SELECT` kadar hızlı değildir.
