"""Send three Pico ADC readings to deej over the USB serial console."""

from machine import ADC
from time import sleep_ms


sliders = (ADC(26), ADC(27), ADC(28))

while True:
    print("|".join(str(slider.read_u16()) for slider in sliders))
    sleep_ms(20)
